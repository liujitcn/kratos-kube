package task

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/liujitcn/kratos-kit/secretcrypto"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kube-kit/client"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// ClusterIdentity 读取系统命名空间的稳定 UID，用于识别实际集群。
func ClusterIdentity(ctx context.Context, kube *client.Client) (string, error) {
	namespace, err := kube.Kubernetes.CoreV1().Namespaces().Get(ctx, "kube-system", metav1.GetOptions{})
	if err != nil || namespace.UID == "" {
		return "", fmt.Errorf("无法验证集群身份，请检查 kube-system 命名空间读取权限")
	}
	return string(namespace.UID), nil
}

// verifyClusterIdentity 固定首次验证的集群身份，拒绝将不同实际集群写入相同历史记录。
func (s *MonitorTask) verifyClusterIdentity(ctx context.Context, cluster clusterRecord, kube *client.Client) error {
	uid, err := ClusterIdentity(ctx, kube)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current clusterRecord
		err := tx.Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND tenant_id=? AND project_id=? AND status=1 AND deleted_at=0", cluster.ID, cluster.TenantID, cluster.ProjectID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&current).Error
		if err != nil {
			return err
		}
		if current.CredentialID != cluster.CredentialID || current.AuthType != cluster.AuthType || current.ContextName != cluster.ContextName {
			return fmt.Errorf("集群连接配置已更新")
		}
		if current.ClusterUID != "" && current.ClusterUID != uid {
			return fmt.Errorf("实际集群身份不一致，请重新登记集群")
		}
		if current.ClusterUID == "" {
			return tx.Table("cluster_info").Where("id=? AND (cluster_uid IS NULL OR cluster_uid='')", cluster.ID).UpdateColumn("cluster_uid", uid).Error
		}
		return nil
	})
}

// connectionConfig 仅加载平台预先登记的凭据，拒绝依赖外部命令或本地文件的认证方式。
func (s *MonitorTask) connectionConfig(ctx context.Context, cluster clusterRecord) (*rest.Config, error) {
	if cluster.AuthType == 2 {
		config, err := client.InCluster()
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
	err := s.db.WithContext(ctx).Table("cluster_credential").Where("id=? AND tenant_id=? AND project_id=? AND credential_type=1 AND status=1 AND deleted_at=0", cluster.CredentialID, cluster.TenantID, cluster.ProjectID).Take(&credential).Error
	if err != nil {
		return nil, err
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
	if cluster.CertificateAuthority != "" || cluster.InsecureSkipTLSVerify || cluster.ProxyURL != "" || user.Exec != nil || user.AuthProvider != nil || user.TokenFile != "" || user.ClientCertificate != "" || user.ClientKey != "" || user.Impersonate != "" || len(user.ImpersonateGroups) > 0 || len(user.ImpersonateUserExtra) > 0 {
		return nil, fmt.Errorf("不支持的集群凭据配置")
	}
	var endpoint *url.URL
	endpoint, err = url.Parse(cluster.Server)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil {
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
