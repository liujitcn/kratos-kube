package task

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/go-kratos/kratos/v3/log"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kratos-kube/backend/internal/task/rollout"
	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/resource"
	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/restmapper"
	"k8s.io/client-go/util/csaupgrade"
	"k8s.io/client-go/util/retry"
)

const applicationDeploymentLabel = "kratos-kube.io/deployment-id"
const applicationIDLabel = "kratos-kube.io/application-id"
const applicationVersionAnnotation = "kratos-kube.io/application-version"
const applicationFieldManager = "kratos-kube-application"

var deploymentImageField = regexp.MustCompile(`^\.spec\.template\.spec\.containers\[name="[a-z0-9-]+"\]\.image$`)

// ApplicationResourceRef 记录资源身份及各 Deployment 上次确认的版本注解，不包含敏感配置。
type ApplicationResourceRef struct {
	APIVersion string `json:"api_version"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Version    string `json:"version,omitempty"`
}

// ApplicationRelease 描述一次应用发布的目标快照和已有资源清单。
type ApplicationRelease struct {
	ClusterID                                       int64
	Namespace, ApplicationID, DeploymentID, Version string
	Objects                                         []*unstructured.Unstructured
	Previous                                        []ApplicationResourceRef
}

// ApplicationReleaseItem 记录独立资源执行结果。
type ApplicationReleaseItem struct {
	ApplicationResourceRef
	Action  string `json:"action"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// ApplicationReleaseOutcome 返回发布状态和逐资源执行摘要。
type ApplicationReleaseOutcome struct {
	Status  int
	Message string
	Items   []ApplicationReleaseItem
}

type applicationReleaseStep struct {
	ref    ApplicationResourceRef
	object *unstructured.Unstructured
	live   *unstructured.Unstructured
	action string
}

// RunApplicationRelease 校验集群真实身份并执行应用发布预检或实际提交。
func (s *MonitorTask) RunApplicationRelease(ctx context.Context, release ApplicationRelease, preview bool) ApplicationReleaseOutcome {
	var cluster clusterRecord
	err := s.db.WithContext(ctx).Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND status=1 AND deleted_at=0", release.ClusterID).Take(&cluster).Error
	if err != nil {
		return ApplicationReleaseOutcome{Status: 4, Message: "集群已停用或不可用"}
	}
	var config *rest.Config
	config, err = s.connectionConfig(ctx, cluster)
	if err != nil {
		return ApplicationReleaseOutcome{Status: 4, Message: "集群连接配置不可用"}
	}
	var kube *client.Client
	kube, err = client.New(config)
	if err != nil {
		return ApplicationReleaseOutcome{Status: 4, Message: "集群客户端不可用"}
	}
	if err = s.verifyClusterIdentity(ctx, cluster, kube); err != nil {
		return ApplicationReleaseOutcome{Status: 4, Message: "无法验证集群身份"}
	}
	_, err = kube.Kubernetes.CoreV1().Namespaces().Get(ctx, release.Namespace, v1.GetOptions{})
	if err != nil {
		return ApplicationReleaseOutcome{Status: 4, Message: "目标命名空间不可用"}
	}
	mapper := restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(kube.Discovery))
	out := executeApplicationRelease(ctx, resource.Client{Dynamic: kube.Dynamic, Mapper: mapper}, release, preview)
	if preview || out.Status != 3 {
		return out
	}
	for i := range out.Items {
		item := &out.Items[i]
		if item.Kind != "Deployment" || item.APIVersion != "apps/v1" || item.Action == "delete" || item.Action == "skip" {
			continue
		}
		err = wait.PollUntilContextTimeout(ctx, 2*time.Second, 2*time.Minute, true, func(ctx context.Context) (bool, error) {
			var d *appsv1.Deployment
			d, err = kube.Kubernetes.AppsV1().Deployments(release.Namespace).Get(ctx, item.Name, v1.GetOptions{})
			if err != nil {
				return false, err
			}
			if d.Labels[applicationDeploymentLabel] != release.DeploymentID || d.Annotations[applicationVersionAnnotation] != release.Version || rollout.Stalled(d) {
				return false, fmt.Errorf("部署身份发生变化或滚动更新超时")
			}
			if d.Spec.Replicas != nil && *d.Spec.Replicas == 0 {
				return d.Status.ObservedGeneration >= d.Generation && d.Status.Replicas == 0, nil
			}
			return rollout.Healthy(d), nil
		})
		if err != nil {
			item.Status, item.Message = "failed", "部署健康检查未通过，请核对工作负载"
			out.Status, out.Message = 6, item.Message
			return out
		}
	}
	return out
}

// executeApplicationRelease 先对全部变更执行服务端预检，再按计划提交，集群错误详情仅用于服务端诊断。
func executeApplicationRelease(ctx context.Context, c resource.Client, release ApplicationRelease, preview bool) ApplicationReleaseOutcome {
	plan, err := applicationReleasePlan(release)
	if err != nil {
		return ApplicationReleaseOutcome{Status: 4, Message: err.Error()}
	}
	out := ApplicationReleaseOutcome{Status: 3, Items: make([]ApplicationReleaseItem, len(plan))}
	for i := range plan {
		step := &plan[i]
		out.Items[i] = ApplicationReleaseItem{ApplicationResourceRef: step.ref, Action: step.action, Status: "pending"}
	}
	for i := range plan {
		step := &plan[i]
		var mapping *meta.RESTMapping
		gvk := applicationGVK(step.ref)
		mapping, err = c.Mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
		if err != nil || mapping.Scope.Name() != meta.RESTScopeNameNamespace {
			out.Items[i].Status = "failed"
			out.Items[i].Message = "资源类型不存在或不属于命名空间"
			out.Status = 4
			out.Message = "应用资源预检失败"
			return out
		}
		step.live, err = c.Get(ctx, gvk, release.Namespace, step.ref.Name)
		if apierrors.IsNotFound(err) {
			step.live = nil
			if step.action == "delete" {
				step.action = "skip"
			} else {
				step.action = "create"
			}
		} else if err != nil || !applicationOwns(step.live, release.DeploymentID) {
			out.Items[i].Status = "failed"
			out.Items[i].Message = "无法读取资源或资源属于其他应用"
			out.Status = 4
			out.Message = "应用资源预检失败"
			return out
		} else if step.action != "delete" {
			step.action = "apply"
		}
		out.Items[i].Action = step.action
		if err = applyApplicationStep(ctx, c, release.Namespace, *step, true); err != nil {
			logApplicationStepFailure(ctx, release, *step, true, err)
			out.Items[i].Status = "failed"
			out.Items[i].Message = "集群拒绝预检，请检查资源配置、权限及冲突"
			out.Status = 4
			out.Message = "应用资源预检失败"
			return out
		}
		out.Items[i].Status = "ready"
	}
	if preview {
		return out
	}
	for i, step := range plan {
		err = applyApplicationStep(ctx, c, release.Namespace, step, false)
		if err != nil {
			logApplicationStepFailure(ctx, release, step, false, err)
			out.Items[i].Status = "failed"
			out.Items[i].Message = "资源提交失败或结果无法确认"
			out.Status = 6
			out.Message = "应用发布部分失败或需要核对"
			for j := i + 1; j < len(out.Items); j++ {
				out.Items[j].Status = "pending"
			}
			return out
		}
		out.Items[i].Status = "succeeded"
	}
	out.Message = "全部资源操作已被集群确认"
	return out
}

// applyApplicationStep 复核资源身份和版本，对已托管资源以发布清单为准执行预检或提交。
func applyApplicationStep(ctx context.Context, c resource.Client, namespace string, step applicationReleaseStep, preview bool) error {
	var dryRun []string
	if preview {
		dryRun = []string{v1.DryRunAll}
	}
	var result *unstructured.Unstructured
	var err error
	switch step.action {
	case "skip":
		return nil
	case "create":
		result, err = c.Create(ctx, step.object, v1.CreateOptions{DryRun: dryRun, FieldManager: applicationFieldManager, FieldValidation: v1.FieldValidationStrict})
	case "apply", "delete":
		uid := step.live.GetUID()
		if uid == "" || step.live.GetResourceVersion() == "" {
			return fmt.Errorf("资源身份不完整")
		}
		err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
			var current *unstructured.Unstructured
			current, err = c.Get(ctx, applicationGVK(step.ref), namespace, step.ref.Name)
			if err != nil {
				return err
			}
			if current.GetUID() != uid || !applicationOwns(current, step.live.GetLabels()[applicationDeploymentLabel]) {
				return fmt.Errorf("资源身份或归属已变化")
			}
			version := current.GetResourceVersion()
			if step.action == "delete" {
				return c.Delete(ctx, applicationGVK(step.ref), namespace, step.ref.Name, v1.DeleteOptions{DryRun: dryRun, Preconditions: &v1.Preconditions{UID: &uid, ResourceVersion: &version}})
			}
			obj := step.object.DeepCopy()
			obj.SetResourceVersion(version)
			opts := v1.ApplyOptions{DryRun: dryRun, FieldManager: applicationFieldManager}
			result, err = c.Apply(ctx, obj, opts)
			// 仅接管本次资源版本中已确认的普通容器镜像冲突。资源版本变更后重新做非强制校验。
			if err != nil && version != "" && deploymentImageConflict(step.ref, err) {
				opts.Force = true
				result, err = c.Apply(ctx, obj, opts)
			}
			return err
		})
		if step.action == "apply" {
			break
		}
		if err != nil || preview {
			return err
		}
		// 删除 API 受理后可能仍有 finalizer。等待原资源 UID 确认消失再推进版本。
		return wait.PollUntilContextTimeout(ctx, 200*time.Millisecond, 15*time.Second, true, func(ctx context.Context) (bool, error) {
			var current *unstructured.Unstructured
			current, err = c.Get(ctx, applicationGVK(step.ref), namespace, step.ref.Name)
			if apierrors.IsNotFound(err) {
				return true, nil
			}
			if err != nil {
				return false, err
			}
			return current.GetUID() != uid, nil
		})
	default:
		return fmt.Errorf("不支持的应用资源操作")
	}
	if err != nil {
		return err
	}
	if result == nil || result.GetName() != step.ref.Name || result.GetNamespace() != namespace || (!preview && result.GetUID() == "") || (step.live != nil && result.GetUID() != step.live.GetUID()) || !applicationOwns(result, step.object.GetLabels()[applicationDeploymentLabel]) {
		return fmt.Errorf("应用资源提交结果需要核对")
	}
	if step.action == "create" && !preview {
		// Create 保证同名资源不会被覆盖。将本次创建的 Update 字段所有权迁移为 Apply，供后续版本升级使用。
		return retry.RetryOnConflict(retry.DefaultRetry, func() error {
			var current *unstructured.Unstructured
			current, err = c.Get(ctx, applicationGVK(step.ref), namespace, step.ref.Name)
			if err != nil {
				return err
			}
			if current.GetUID() != result.GetUID() || !applicationOwns(current, step.object.GetLabels()[applicationDeploymentLabel]) {
				return fmt.Errorf("资源字段管理迁移前身份已变化")
			}
			var patch []byte
			patch, err = csaupgrade.UpgradeManagedFieldsPatch(current, sets.New(applicationFieldManager), applicationFieldManager)
			if err != nil || len(patch) == 0 {
				return err
			}
			var migrated *unstructured.Unstructured
			migrated, err = c.Patch(ctx, applicationGVK(step.ref), namespace, step.ref.Name, types.JSONPatchType, patch, v1.PatchOptions{FieldManager: applicationFieldManager})
			if err != nil {
				return err
			}
			if migrated.GetUID() != current.GetUID() || !applicationOwns(migrated, step.object.GetLabels()[applicationDeploymentLabel]) {
				return fmt.Errorf("资源字段管理迁移结果需要核对")
			}
			return nil
		})
	}
	return nil
}

// deploymentImageConflict 仅允许接管 Deployment 镜像，混合冲突或缺少字段明细时拒绝强制覆盖。
func deploymentImageConflict(ref ApplicationResourceRef, err error) bool {
	if ref.APIVersion != "apps/v1" || ref.Kind != "Deployment" || !apierrors.IsConflict(err) {
		return false
	}
	status, ok := errors.AsType[*apierrors.StatusError](err)
	if !ok || status.ErrStatus.Details == nil || len(status.ErrStatus.Details.Causes) == 0 {
		return false
	}
	return !slices.ContainsFunc(status.ErrStatus.Details.Causes, func(cause v1.StatusCause) bool {
		return cause.Type != v1.CauseTypeFieldManagerConflict || !deploymentImageField.MatchString(cause.Field)
	})
}

// logApplicationStepFailure 记录发布阶段与集群错误，避免校验错误正文中的配置或凭据进入日志。
func logApplicationStepFailure(ctx context.Context, release ApplicationRelease, step applicationReleaseStep, dryRun bool, err error) {
	logger := log.With("cluster_id", release.ClusterID, "deployment_id", release.DeploymentID,
		"namespace", release.Namespace, "kind", step.ref.Kind, "name", step.ref.Name,
		"action", step.action, "dry_run", dryRun)
	if status, ok := errors.AsType[*apierrors.StatusError](err); ok {
		logger = logger.With("code", status.ErrStatus.Code, "reason", status.ErrStatus.Reason)
		if details := status.ErrStatus.Details; details != nil && len(details.Causes) > 0 {
			cause := details.Causes[0]
			logger = logger.With("cause", cause.Type, "field", cause.Field)
			if cause.Type == v1.CauseTypeFieldManagerConflict {
				logger = logger.With("conflict", cause.Message)
			}
		}
	} else {
		logger = logger.With("error_type", fmt.Sprintf("%T", err))
	}
	logger.WarnContext(ctx, "应用资源操作失败")
}

// applicationReleasePlan 构建按依赖顺序排列的应用资源变更计划并保留历史资源删除项。
func applicationReleasePlan(release ApplicationRelease) ([]applicationReleaseStep, error) {
	if len(validation.IsDNS1123Label(release.Namespace)) > 0 || release.ApplicationID == "" || release.DeploymentID == "" {
		return nil, fmt.Errorf("部署目标身份无效")
	}
	steps := make([]applicationReleaseStep, 0, len(release.Objects)+len(release.Previous))
	seen := make(map[string]bool, len(release.Objects)+len(release.Previous))
	for _, obj := range release.Objects {
		ref := ApplicationResourceRef{APIVersion: obj.GetAPIVersion(), Kind: obj.GetKind(), Name: obj.GetName()}
		id := applicationRefKey(ref)
		if seen[id] {
			return nil, fmt.Errorf("重复发布资源")
		}
		seen[id] = true
		copy := obj.DeepCopy()
		copy.SetNamespace(release.Namespace)
		labels := copy.GetLabels()
		if labels == nil {
			labels = map[string]string{}
		}
		labels[applicationIDLabel] = release.ApplicationID
		labels[applicationDeploymentLabel] = release.DeploymentID
		copy.SetLabels(labels)
		// Pod 及衍生工作负载继承部署身份，以便在资源采集中关联到应用。
		var templatePath []string
		switch copy.GetKind() {
		case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "Job":
			templatePath = []string{"spec", "template", "metadata", "labels"}
		case "CronJob":
			templatePath = []string{"spec", "jobTemplate", "spec", "template", "metadata", "labels"}
		}
		if len(templatePath) > 0 {
			templateLabels, _, err := unstructured.NestedStringMap(copy.Object, templatePath...)
			if err != nil {
				return nil, fmt.Errorf("工作负载模板标签格式无效")
			}
			if templateLabels == nil {
				templateLabels = make(map[string]string)
			}
			templateLabels[applicationIDLabel] = release.ApplicationID
			templateLabels[applicationDeploymentLabel] = release.DeploymentID
			if err = unstructured.SetNestedStringMap(copy.Object, templateLabels, templatePath...); err != nil {
				return nil, err
			}
		}
		annotations := copy.GetAnnotations()
		if annotations == nil {
			annotations = map[string]string{}
		}
		annotations[applicationVersionAnnotation] = release.Version
		copy.SetAnnotations(annotations)
		if copy.GetAPIVersion() == "v1" && copy.GetKind() == "Secret" {
			values, _, err := unstructured.NestedStringMap(copy.Object, "stringData")
			if err != nil {
				// Secret 为 K8s 资源专有名词，且该文案是 i18n legacy key 源文，改首字母会破坏翻译键。
				return nil, fmt.Errorf("Secret stringData 格式无效") //nolint:staticcheck // ST1005: 专有名词大写
			}
			var encoded map[string]string
			encoded, _, err = unstructured.NestedStringMap(copy.Object, "data")
			if err != nil {
				// 同上：文案是 i18n legacy key 源文，不可改动首字母。
				return nil, fmt.Errorf("Secret data 格式无效") //nolint:staticcheck // ST1005: 专有名词大写
			}
			if encoded == nil {
				encoded = map[string]string{}
			}
			for k, v := range values {
				encoded[k] = base64.StdEncoding.EncodeToString([]byte(v))
			}
			if err = unstructured.SetNestedStringMap(copy.Object, encoded, "data"); err != nil {
				return nil, err
			}
			unstructured.RemoveNestedField(copy.Object, "stringData")
		}
		steps = append(steps, applicationReleaseStep{ref: ref, object: copy, action: "apply"})
	}
	slices.SortStableFunc(steps, func(a, b applicationReleaseStep) int {
		return cmp.Compare(applicationResourceOrder(a.ref.Kind), applicationResourceOrder(b.ref.Kind))
	})
	var removals []applicationReleaseStep
	for _, ref := range release.Previous {
		id := applicationRefKey(ref)
		if seen[id] {
			continue
		}
		seen[id] = true
		removals = append(removals, applicationReleaseStep{ref: ref, action: "delete"})
	}
	slices.SortStableFunc(removals, func(a, b applicationReleaseStep) int {
		return cmp.Compare(applicationResourceOrder(b.ref.Kind), applicationResourceOrder(a.ref.Kind))
	})
	return append(steps, removals...), nil
}

// applicationOwns 校验实际资源是否由指定部署实例管理。
func applicationOwns(obj *unstructured.Unstructured, deploymentID string) bool {
	return obj != nil && deploymentID != "" && obj.GetLabels()[applicationDeploymentLabel] == deploymentID
}

// applicationGVK 将资源标识还原为 Kubernetes 资源类型。
func applicationGVK(ref ApplicationResourceRef) schema.GroupVersionKind {
	return schema.FromAPIVersionAndKind(ref.APIVersion, ref.Kind)
}

// applicationRefKey 计算资源在单个命名空间内的身份，忽略 API 版本。
func applicationRefKey(ref ApplicationResourceRef) string {
	return applicationGVK(ref).GroupKind().String() + "/" + ref.Name
}

// applicationResourceOrder 为配置、存储、工作负载和网络资源提供稳定的发布顺序。
func applicationResourceOrder(kind string) int {
	switch kind {
	case "ServiceAccount", "ConfigMap", "Secret", "PersistentVolumeClaim":
		return 1
	case "Service", "Ingress", "HTTPRoute", "HorizontalPodAutoscaler":
		return 3
	default:
		return 2
	}
}
