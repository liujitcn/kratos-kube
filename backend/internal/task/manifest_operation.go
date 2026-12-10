package task

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/resource"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/yaml"
)

// ParseCreateManifest 校验单个受支持的命名空间级部署资源，并统一目标命名空间。
func ParseCreateManifest(namespace, manifest string) (*unstructured.Unstructured, schema.GroupVersionKind, error) {
	if len(validation.IsDNS1123Label(namespace)) > 0 || len(manifest) == 0 || len(manifest) > 256*1024 {
		return nil, schema.GroupVersionKind{}, fmt.Errorf("命名空间或清单长度无效")
	}
	reader := k8syaml.NewYAMLReader(bufio.NewReader(strings.NewReader(manifest)))
	document, err := reader.Read()
	if err != nil {
		return nil, schema.GroupVersionKind{}, fmt.Errorf("无法读取资源清单")
	}
	_, err = reader.Read()
	if err != io.EOF {
		return nil, schema.GroupVersionKind{}, fmt.Errorf("每次只能提交一个资源清单")
	}
	var encoded []byte
	encoded, err = yaml.YAMLToJSONStrict(document)
	if err != nil {
		return nil, schema.GroupVersionKind{}, fmt.Errorf("清单 YAML 格式无效")
	}
	obj := &unstructured.Unstructured{}
	err = obj.UnmarshalJSON(encoded)
	if err != nil {
		return nil, schema.GroupVersionKind{}, fmt.Errorf("清单资源格式无效")
	}
	gvk := obj.GroupVersionKind()
	switch gvk.GroupVersion().String() + "/" + gvk.Kind {
	case "apps/v1/Deployment", "apps/v1/StatefulSet", "apps/v1/DaemonSet", "batch/v1/Job", "batch/v1/CronJob", "v1/Service", "v1/ConfigMap", "networking.k8s.io/v1/Ingress":
	default:
		return nil, schema.GroupVersionKind{}, fmt.Errorf("当前清单资源类型不受支持")
	}
	if len(validation.IsDNS1123Subdomain(obj.GetName())) > 0 || (obj.GetNamespace() != "" && obj.GetNamespace() != namespace) || obj.GetGenerateName() != "" || obj.GetUID() != "" || obj.GetResourceVersion() != "" || obj.GetDeletionTimestamp() != nil || obj.GetGeneration() != 0 || len(obj.GetManagedFields()) != 0 {
		return nil, schema.GroupVersionKind{}, fmt.Errorf("清单资源身份无效，请核对名称及命名空间")
	}
	if _, exists := obj.Object["status"]; exists {
		return nil, schema.GroupVersionKind{}, fmt.Errorf("创建清单不能包含服务端状态")
	}
	obj.SetNamespace(namespace)
	return obj, gvk, nil
}

// CreateManifestOperation 通过已验证的集群连接提交一次明确身份的资源创建操作。
func (s *MonitorTask) CreateManifestOperation(ctx context.Context, clusterID int64, obj *unstructured.Unstructured) WorkloadOutcome {
	var cluster clusterRecord
	err := s.db.WithContext(ctx).Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND status=1 AND deleted_at=0", clusterID).Take(&cluster).Error
	if err != nil {
		return WorkloadOutcome{Status: 4, Message: "集群已停用或不可用"}
	}
	var config *rest.Config
	config, err = s.connectionConfig(ctx, cluster)
	if err != nil {
		return WorkloadOutcome{Status: 4, Message: "集群连接配置不可用"}
	}
	var kube *client.Client
	kube, err = client.New(config)
	if err != nil {
		return WorkloadOutcome{Status: 4, Message: "集群客户端不可用"}
	}
	err = s.verifyClusterIdentity(ctx, cluster, kube)
	if err != nil {
		return WorkloadOutcome{Status: 4, Message: "无法验证集群身份"}
	}
	c := resource.Client{Dynamic: kube.Dynamic, Mapper: resource.NewNamespacedMapper(nil, obj.GroupVersionKind())}
	return executeManifestCreate(ctx, c, obj)
}

// executeManifestCreate 先校验资源创建请求，再提交并核对服务端返回身份。
func executeManifestCreate(ctx context.Context, c resource.Client, obj *unstructured.Unstructured) WorkloadOutcome {
	options := metav1.CreateOptions{FieldManager: "kratos-kube", FieldValidation: metav1.FieldValidationStrict, DryRun: []string{metav1.DryRunAll}}
	_, err := c.Create(ctx, obj, options)
	if err != nil {
		return WorkloadOutcome{Status: 4, Message: "集群预校验失败，请核对清单、目标命名空间及权限"}
	}
	options.DryRun = nil
	var created *unstructured.Unstructured
	created, err = c.Create(ctx, obj, options)
	if err != nil {
		if apierrors.IsAlreadyExists(err) || apierrors.IsConflict(err) || apierrors.IsForbidden(err) || apierrors.IsInvalid(err) || apierrors.IsNotFound(err) || apierrors.IsUnauthorized(err) || apierrors.IsBadRequest(err) {
			return WorkloadOutcome{Status: 4, Message: "集群拒绝资源创建"}
		}
		return WorkloadOutcome{Status: 6, Message: "无法确认集群是否已接受创建，请核对实际状态"}
	}
	if created.GetUID() == "" || created.GetName() != obj.GetName() || created.GetNamespace() != obj.GetNamespace() {
		return WorkloadOutcome{Status: 6, Message: "创建结果需要核对"}
	}
	return WorkloadOutcome{Status: 3, UID: string(created.GetUID()), Version: created.GetResourceVersion(), Message: "创建请求已被集群接受"}
}
