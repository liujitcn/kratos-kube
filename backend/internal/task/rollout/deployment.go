package rollout

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
)

const (
	deploymentLabel     = "kratos-kube.io/deployment-id"
	versionAnnotation   = "kratos-kube.io/application-version"
	operationAnnotation = "kratos-kube.io/upgrade-operation"
)

// Plan 保存镜像变更、目标身份和健康检查进度，不持久化工作负载中的配置或凭据。
type Plan struct {
	Namespace, Workload, Container, DeploymentID, Operation string
	PreviousVersion, Version, PreviousImage, Image          string
	UID                                                     types.UID
	SpecDigest                                              string
	Timeout                                                 int32
	Rollback, RollingBack                                   bool
	Deadline                                                time.Time
}

// Prepare 固定目标身份和规格，预检与实际提交使用同一份资源版本。
func (p *Plan) Prepare(ctx context.Context, k kubernetes.Interface) (*appsv1.Deployment, error) {
	d, err := k.AppsV1().Deployments(p.Namespace).Get(ctx, p.Workload, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("读取升级目标失败: %w", err)
	}
	p.UID = d.UID
	index := p.index(d, p.PreviousImage, p.PreviousVersion)
	if p.UID == "" || index < 0 || !Healthy(d) || d.Spec.Strategy.Type != appsv1.RollingUpdateDeploymentStrategyType || d.Spec.Template.Spec.Containers[index].ReadinessProbe == nil {
		return nil, errors.New("升级目标归属、版本、就绪探针或滚动更新状态不符合要求")
	}
	p.SpecDigest, err = specDigest(d, index)
	if err != nil {
		return nil, err
	}
	if err = p.Apply(ctx, k, d, true); err != nil {
		return nil, fmt.Errorf("集群拒绝镜像升级预检: %w", err)
	}
	return d, nil
}

// Apply 只变更指定容器镜像和版本、操作注解，拒绝覆盖并发更新或同名重建的对象。
func (p *Plan) Apply(ctx context.Context, k kubernetes.Interface, d *appsv1.Deployment, preview bool) error {
	from, to, oldVersion, version, operation := p.PreviousImage, p.Image, p.PreviousVersion, p.Version, p.Operation
	if p.RollingBack {
		from, to, oldVersion, version = to, from, version, oldVersion
		operation += "-rollback"
	}
	index := p.index(d, from, oldVersion)
	if index < 0 || d.ResourceVersion == "" {
		return errors.New("升级资源身份或基线已变化")
	}
	patch, err := json.Marshal([]map[string]string{
		{"op": "test", "path": "/metadata/uid", "value": string(d.UID)},
		{"op": "test", "path": "/metadata/resourceVersion", "value": d.ResourceVersion},
		{"op": "replace", "path": fmt.Sprintf("/spec/template/spec/containers/%d/image", index), "value": to},
		{"op": "replace", "path": "/metadata/annotations/kratos-kube.io~1application-version", "value": version},
		{"op": "add", "path": "/metadata/annotations/kratos-kube.io~1upgrade-operation", "value": operation},
	})
	if err != nil {
		return err
	}
	opts := metav1.PatchOptions{FieldManager: "kratos-kube-application", FieldValidation: metav1.FieldValidationStrict}
	if preview {
		opts.DryRun = []string{metav1.DryRunAll}
	}
	_, err = k.AppsV1().Deployments(p.Namespace).Patch(ctx, p.Workload, types.JSONPatchType, patch, opts)
	return err
}

// Observe 每轮只读取一次部署，重启后依据操作注解恢复进度，不重复提交升级。
func (p *Plan) Observe(ctx context.Context, k kubernetes.Interface, now time.Time) (string, error) {
	d, err := k.AppsV1().Deployments(p.Namespace).Get(ctx, p.Workload, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return "unknown", nil
	}
	if err != nil {
		return "", err
	}
	operation := d.Annotations[operationAnnotation]
	index := p.index(d, p.Image, p.Version)
	if operation != p.Operation {
		index = p.index(d, p.PreviousImage, p.PreviousVersion)
	}
	if index < 0 {
		return "unknown", nil
	}
	var digest string
	digest, err = specDigest(d, index)
	if err != nil {
		return "", err
	}
	if digest != p.SpecDigest {
		return "unknown", nil
	}
	switch operation {
	case p.Operation + "-rollback":
		if Healthy(d) {
			return "rolled_back", nil
		}
		// 回滚已生效但响应丢失时，从集群恢复检查阶段。
		if !p.RollingBack {
			p.RollingBack = true
			p.Deadline = now.Add(time.Duration(p.Timeout) * time.Second)
		}
	case p.Operation:
		if p.RollingBack {
			return "unknown", nil
		}
		if Healthy(d) {
			return "succeeded", nil
		}
	default:
		// 记录已落库但升级请求未送达时，等提交超时后核实原版本。
		if !p.RollingBack && Healthy(d) {
			if now.Before(p.Deadline) {
				return "running", nil
			}
			return "failed", nil
		}
		return "unknown", nil
	}
	if !Stalled(d) && now.Before(p.Deadline) {
		return "running", nil
	}
	if !p.Rollback || p.RollingBack {
		return "unknown", nil
	}
	p.RollingBack = true
	p.Deadline = now.Add(time.Duration(p.Timeout) * time.Second)
	if err = p.Apply(ctx, k, d, false); err != nil {
		if apierrors.IsForbidden(err) || apierrors.IsInvalid(err) || apierrors.IsNotFound(err) {
			return "unknown", nil
		}
		return "", fmt.Errorf("提交回滚失败: %w", err)
	}
	return "running", nil
}

// index 校验固定的部署身份、版本注解与容器镜像。
func (p *Plan) index(d *appsv1.Deployment, image, version string) int {
	if d.UID != p.UID || d.DeletionTimestamp != nil || d.Labels[deploymentLabel] != p.DeploymentID || d.Annotations[versionAnnotation] != version {
		return -1
	}
	return slices.IndexFunc(d.Spec.Template.Spec.Containers, func(c corev1.Container) bool { return c.Name == p.Container && c.Image == image })
}

// Healthy 检查控制器代次及全部副本，防止旧副本可用掩盖新镜像失败。
func Healthy(d *appsv1.Deployment) bool {
	if d.Spec.Replicas == nil || *d.Spec.Replicas <= 0 || d.DeletionTimestamp != nil || d.Spec.Paused {
		return false
	}
	n, s := *d.Spec.Replicas, d.Status
	return s.ObservedGeneration >= d.Generation && s.UpdatedReplicas == n && s.Replicas == n && s.ReadyReplicas == n && s.AvailableReplicas == n && s.UnavailableReplicas == 0 && !Stalled(d)
}

// Stalled 只接受当前代次的进度超时信号。
func Stalled(d *appsv1.Deployment) bool {
	return d.Status.ObservedGeneration >= d.Generation && slices.ContainsFunc(d.Status.Conditions, func(c appsv1.DeploymentCondition) bool {
		return c.Type == appsv1.DeploymentProgressing && c.Status == corev1.ConditionFalse && c.Reason == "ProgressDeadlineExceeded"
	})
}

// specDigest 忽略单独校验的镜像，防止重启后回滚覆盖并发修改的部署规格。
func specDigest(d *appsv1.Deployment, index int) (string, error) {
	spec := d.Spec.DeepCopy()
	spec.Template.Spec.Containers[index].Image = ""
	raw, err := json.Marshal(spec)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}
