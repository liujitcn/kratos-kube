package task

import (
	"context"
	"fmt"
	"time"

	autoscalingv1 "k8s.io/api/autoscaling/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/resource"
	"github.com/liujitcn/kube-kit/workload"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"
)

// WorkloadOperation 表示已确认身份和版本的工作负载操作。
type WorkloadOperation struct {
	ClusterID                                   int64
	Kind, Namespace, Name, UID, Version, Action string
	Replicas                                    int32
	StartedAt                                   time.Time
}

// WorkloadOutcome 返回操作状态及服务端接受的新版本。
type WorkloadOutcome struct {
	Status                int
	UID, Version, Message string
}

// RunWorkloadOperation 执行带资源版本前置条件的受控工作负载操作。
func (s *MonitorTask) RunWorkloadOperation(ctx context.Context, operation WorkloadOperation) WorkloadOutcome {
	var cluster clusterRecord
	err := s.db.WithContext(ctx).Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND status=1 AND deleted_at=0", operation.ClusterID).Take(&cluster).Error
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
	gvk := schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: operation.Kind}
	mapper := resource.NewNamespacedMapper(nil, gvk)
	c := resource.Client{Dynamic: kube.Dynamic, Mapper: mapper}
	return executeWorkloadOperation(ctx, c, gvk, operation)
}

// executeWorkloadOperation 在读取的原版本上执行操作，无法确认的提交结果保持未知。
func executeWorkloadOperation(ctx context.Context, c resource.Client, gvk schema.GroupVersionKind, operation WorkloadOperation) WorkloadOutcome {
	live, err := c.Get(ctx, gvk, operation.Namespace, operation.Name)
	if err != nil || string(live.GetUID()) != operation.UID || live.GetResourceVersion() != operation.Version {
		return WorkloadOutcome{Status: 4, Message: "资源身份或版本已变化，请刷新后重试"}
	}
	var updated *unstructured.Unstructured
	switch operation.Action {
	case "scale":
		var scale *autoscalingv1.Scale
		scale, err = c.GetScale(ctx, gvk, operation.Namespace, operation.Name, metav1.GetOptions{})
		if err != nil || scale.UID != live.GetUID() || scale.ResourceVersion != live.GetResourceVersion() {
			return WorkloadOutcome{Status: 4, Message: "扩缩容前资源身份或版本已变化"}
		}
		scale, err = c.UpdateScale(ctx, gvk, scale, operation.Replicas, metav1.UpdateOptions{})
		if err == nil {
			if string(scale.UID) != operation.UID || scale.Spec.Replicas != operation.Replicas {
				return WorkloadOutcome{Status: 6, Message: "扩缩容结果需要核对"}
			}
			return WorkloadOutcome{Status: 3, Version: scale.ResourceVersion, Message: "扩缩容请求已被集群接受"}
		}
	case "restart":
		updated, err = workload.Restart(ctx, c, live, operation.StartedAt)
	default:
		return WorkloadOutcome{Status: 4, Message: "不支持的工作负载操作"}
	}
	if err != nil {
		if apierrors.IsConflict(err) || apierrors.IsForbidden(err) || apierrors.IsInvalid(err) || apierrors.IsNotFound(err) || apierrors.IsUnauthorized(err) {
			return WorkloadOutcome{Status: 4, Message: "集群拒绝操作，资源版本或权限可能已变化"}
		}
		return WorkloadOutcome{Status: 6, Message: "无法确认集群是否已接受操作，请核对实际状态"}
	}
	if string(updated.GetUID()) != operation.UID {
		return WorkloadOutcome{Status: 6, Message: "操作后的资源身份不一致"}
	}
	return WorkloadOutcome{Status: 3, Version: updated.GetResourceVersion(), Message: fmt.Sprintf("%s 请求已被集群接受", operation.Action)}
}
