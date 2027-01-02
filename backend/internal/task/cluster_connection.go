package task

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/liujitcn/kratos-kit/secretcrypto"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kube-kit/client"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// liveReadClient 仅为已授权的实时查询建立连接，并在读取前校验集群身份。
func (s *MonitorTask) liveReadClient(ctx context.Context, clusterID int64) (*client.Client, *rest.Config, error) {
	var cluster clusterRecord
	err := s.db.WithContext(ctx).Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND status=1 AND deleted_at=0", clusterID).Take(&cluster).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, errorsx.Conflict("集群已停用或不可用")
	}
	if err != nil {
		return nil, nil, err
	}
	var config *rest.Config
	config, err = s.connectionConfig(ctx, cluster)
	if err != nil {
		return nil, nil, errorsx.WrapIfNeeded(err, errorsx.Conflict("集群连接配置不可用"))
	}
	var kube *client.Client
	kube, err = client.New(config)
	if err != nil {
		return nil, nil, errorsx.Conflict("集群客户端不可用")
	}
	err = s.verifyClusterIdentity(ctx, cluster, kube)
	if err != nil {
		return nil, nil, err
	}
	return kube, config, nil
}

// verifyClusterIdentity 固定首次验证的集群身份，拒绝将不同实际集群写入相同历史记录。
func (s *MonitorTask) verifyClusterIdentity(ctx context.Context, cluster clusterRecord, kube *client.Client) error {
	uid, err := ClusterIdentity(ctx, kube)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current clusterRecord
		err = tx.Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND tenant_id=? AND project_id=? AND status=1 AND deleted_at=0", cluster.ID, cluster.TenantID, cluster.ProjectID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errorsx.Conflict("集群已停用或不可用")
		}
		if err != nil {
			return err
		}
		if current.CredentialID != cluster.CredentialID || current.AuthType != cluster.AuthType || current.ContextName != cluster.ContextName || current.APIServer != cluster.APIServer {
			return errorsx.Conflict("集群连接已经更新，请刷新后重试")
		}
		if current.ClusterUID != "" && current.ClusterUID != uid {
			return errorsx.Conflict("实际集群身份不一致，请重新登记集群")
		}
		if current.ClusterUID == "" {
			return tx.Table("cluster_info").Where("id=? AND (cluster_uid IS NULL OR cluster_uid='')", cluster.ID).UpdateColumn("cluster_uid", uid).Error
		}
		return nil
	})
}

// connectionConfig 仅加载平台预先登记的凭据，拒绝依赖外部命令或本地文件的认证方式。
func (s *MonitorTask) connectionConfig(ctx context.Context, cluster clusterRecord) (*rest.Config, error) {
	var err error
	if cluster.AuthType == 2 {
		var config *rest.Config
		config, err = client.InCluster()
		if err != nil {
			return nil, err
		}
		config.Timeout = 15 * time.Second
		return config, nil
	}
	if cluster.AuthType != 1 || cluster.CredentialID <= 0 {
		return nil, fmt.Errorf("集群接入配置无效")
	}
	var credential struct{ SecretData string }
	err = s.db.WithContext(ctx).Table("cluster_credential").Where("id=? AND tenant_id=? AND project_id=? AND credential_type=1 AND status=1 AND deleted_at=0", cluster.CredentialID, cluster.TenantID, cluster.ProjectID).Take(&credential).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errorsx.Conflict("集群凭据不可用")
	}
	if err != nil {
		return nil, errorsx.Internal("").WithCause(err)
	}
	key := sdk.Runtime.GetKey()
	if key == nil {
		return nil, fmt.Errorf("集群凭据密钥未初始化")
	}
	var derived []byte
	derived, err = key.Derive(ctx, "kratos-kube:cluster:credential")
	if err != nil {
		return nil, err
	}
	var raw string
	raw, err = secretcrypto.DecryptFieldEnvelope(derived, fmt.Sprintf("cluster_credential:%d:%d:%d", cluster.TenantID, cluster.ProjectID, cluster.CredentialID), credential.SecretData)
	if err != nil {
		return nil, err
	}
	return KubeconfigConnection([]byte(raw), cluster.ContextName)
}

// ClusterIdentity 读取系统命名空间的稳定 UID，用于识别实际集群。
func ClusterIdentity(ctx context.Context, kube *client.Client) (string, error) {
	namespace, err := kube.Kubernetes.CoreV1().Namespaces().Get(ctx, "kube-system", v1.GetOptions{})
	if apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err) {
		return "", errorsx.PermissionDenied("无法验证集群身份，请检查 kube-system 命名空间读取权限")
	}
	if err != nil || namespace.UID == "" {
		return "", errorsx.Conflict("集群 API 不可用")
	}
	return string(namespace.UID), nil
}

// clusterReadError 只转换来自 Kubernetes 的读取错误，避免返回原始地址、凭据或资源内容。
func clusterReadError(err error) error {
	switch {
	case apierrors.IsForbidden(err), apierrors.IsUnauthorized(err):
		return errorsx.PermissionDenied("集群凭据没有所需的读取权限")
	case apierrors.IsNotFound(err):
		return errorsx.ResourceNotFound("资源不存在或无访问权限")
	case apierrors.IsConflict(err), apierrors.IsGone(err):
		return errorsx.Conflict("资源索引已变化，请刷新后重试")
	case apierrors.IsTooManyRequests(err):
		return errorsx.RateLimited("")
	default:
		return errorsx.Conflict("集群 API 不可用")
	}
}

// KubeconfigConnection 验证静态认证配置后构建只读观测连接。
func KubeconfigConnection(raw []byte, contextName string) (*rest.Config, error) {
	cfg, err := clientcmd.Load(raw)
	if err != nil {
		return nil, fmt.Errorf("集群凭据格式无效")
	}
	if contextName == "" {
		contextName = cfg.CurrentContext
	}
	selected := cfg.Contexts[contextName]
	if selected == nil {
		return nil, fmt.Errorf("集群上下文不存在")
	}
	cluster := cfg.Clusters[selected.Cluster]
	user := cfg.AuthInfos[selected.AuthInfo]
	if cluster == nil || user == nil {
		return nil, fmt.Errorf("缺少集群连接信息")
	}
	if cluster.CertificateAuthority != "" || cluster.InsecureSkipTLSVerify || cluster.ProxyURL != "" || user.Exec != nil || user.AuthProvider != nil || user.TokenFile != "" || user.ClientCertificate != "" || user.ClientKey != "" || user.Impersonate != "" || user.ImpersonateUID != "" || len(user.ImpersonateGroups) > 0 || len(user.ImpersonateUserExtra) > 0 {
		return nil, fmt.Errorf("不支持的集群凭据配置")
	}
	var endpoint *url.URL
	endpoint, err = url.Parse(cluster.Server)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, fmt.Errorf("集群连接地址无效")
	}
	var config *rest.Config
	config, err = client.FromKubeconfig(raw, contextName)
	if err != nil {
		return nil, err
	}
	config.Timeout = 15 * time.Second
	return config, nil
}
