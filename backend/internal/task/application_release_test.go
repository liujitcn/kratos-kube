package task

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/resource"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/managedfields/managedfieldstest"
	"k8s.io/client-go/applyconfigurations"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/restmapper"
	k8stesting "k8s.io/client-go/testing"
)

// TestApplicationReleasePlan 验证发布资源优先级、版本删除项和部署归属标识。
func TestApplicationReleasePlan(t *testing.T) {
	objects, err := ParseApplicationManifest("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: demo\nspec:\n  template:\n    metadata:\n      labels:\n        app: demo\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: config\n---\napiVersion: v1\nkind: Service\nmetadata:\n  name: demo\n")
	if err != nil {
		t.Fatal(err)
	}
	previous := []ApplicationResourceRef{{APIVersion: "networking.k8s.io/v1", Kind: "Ingress", Name: "old"}, {APIVersion: "apps/v1", Kind: "Deployment", Name: "demo"}}
	plan, err := applicationReleasePlan(ApplicationRelease{Namespace: "demo", ApplicationID: "10", DeploymentID: "20", Version: "v1", Objects: objects, Previous: previous})
	if err != nil || len(plan) != 4 {
		t.Fatalf("发布计划异常: %v", err)
	}
	if plan[0].ref.Kind != "ConfigMap" || plan[1].ref.Kind != "Deployment" || plan[3].action != "delete" {
		t.Fatal("未按资源依赖排序或未识别删除资源")
	}
	for _, step := range plan[:3] {
		if step.object.GetNamespace() != "demo" || step.object.GetLabels()[applicationDeploymentLabel] != "20" {
			t.Fatal("部署身份缺失")
		}
		if resourceLabels(step.object.GetLabels())[applicationDeploymentLabel] != "20" {
			t.Fatal("采集投影丢失部署身份")
		}
		if step.ref.Kind == "Deployment" {
			labels, _, labelErr := unstructured.NestedStringMap(step.object.Object, "spec", "template", "metadata", "labels")
			if labelErr != nil || labels[applicationDeploymentLabel] != "20" || labels["app"] != "demo" {
				t.Fatal("Pod 模板未关联部署或覆盖了原有标签")
			}
		}
	}
	if objects[0].GetNamespace() != "" {
		t.Fatal("版本快照被修改")
	}
	foreign := &unstructured.Unstructured{}
	foreign.SetLabels(map[string]string{applicationDeploymentLabel: "30"})
	if applicationOwns(foreign, "20") {
		t.Fatal("其他部署实例的资源不能被修改")
	}
}

// TestApplicationReleaseImageConflict 验证人工改过镜像的托管应用仍可预检和升级。
func TestApplicationReleaseImageConflict(t *testing.T) {
	objects, err := ParseApplicationManifest("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: shop\nspec:\n  template:\n    spec:\n      containers:\n      - name: shop\n        image: shop:0.0.5\n")
	if err != nil {
		t.Fatal(err)
	}
	release := ApplicationRelease{Namespace: "demo", ApplicationID: "10", DeploymentID: "20", Version: "0.0.5", Objects: objects}
	live := objects[0].DeepCopy()
	live.SetNamespace(release.Namespace)
	live.SetUID("shop-uid")
	live.SetResourceVersion("42")
	live.SetLabels(map[string]string{applicationDeploymentLabel: release.DeploymentID})
	err = unstructured.SetNestedSlice(live.Object, []any{map[string]any{"name": "shop", "image": "shop:0.0.3"}}, "spec", "template", "spec", "containers")
	if err != nil {
		t.Fatal(err)
	}
	live.SetManagedFields([]metav1.ManagedFieldsEntry{{
		Manager: "kubectl-set", Operation: metav1.ManagedFieldsOperationUpdate, APIVersion: "apps/v1", FieldsType: "FieldsV1",
		FieldsV1: metav1.NewFieldsV1(`{"f:spec":{"f:template":{"f:spec":{"f:containers":{"k:{\"name\":\"shop\"}":{"f:image":{}}}}}}}`),
	}})

	// 动态客户端默认不处理字段所有权，交给 Kubernetes 的字段管理器执行真实合并。
	gvk := live.GroupVersionKind()
	manager := managedfieldstest.NewFakeFieldManager(applyconfigurations.NewTypeConverter(scheme.Scheme), gvk)
	dynamicClient := fake.NewSimpleDynamicClient(runtime.NewScheme(), live)
	c := resource.Client{Dynamic: dynamicClient, Mapper: resource.NewNamespacedMapper(nil, gvk)}
	var previews, commits int
	dynamicClient.PrependReactor("patch", "deployments", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch := action.(k8stesting.PatchActionImpl)
		opts := patch.GetPatchOptions()
		obj := &unstructured.Unstructured{}
		err = obj.UnmarshalJSON(patch.GetPatch())
		if err != nil {
			return true, nil, err
		}
		if patch.GetPatchType() != types.ApplyPatchType || opts.FieldManager != applicationFieldManager || obj.GetResourceVersion() != live.GetResourceVersion() {
			t.Fatal("提交方式、字段管理者或资源版本不正确")
		}
		var result runtime.Object
		result, err = manager.Apply(live.DeepCopy(), obj, opts.FieldManager, opts.Force != nil && *opts.Force)
		if err != nil {
			return true, nil, err
		}
		if slices.Equal(opts.DryRun, []string{metav1.DryRunAll}) {
			previews++
		} else if len(opts.DryRun) == 0 {
			commits++
			var deployed appsv1.Deployment
			err = resource.FromUnstructured(result.(*unstructured.Unstructured).Object, &deployed)
			if err != nil || len(deployed.Spec.Template.Spec.Containers) != 1 || deployed.Spec.Template.Spec.Containers[0].Image != "shop:0.0.5" {
				t.Fatalf("镜像未升级到目标版本: %v", err)
			}
		}
		return true, result, nil
	})
	out := executeApplicationRelease(t.Context(), c, release, true)
	if out.Status != 3 || previews != 1 || commits != 0 {
		t.Fatalf("镜像升级预检异常: %+v", out)
	}
	out = executeApplicationRelease(t.Context(), c, release, false)
	if out.Status != 3 || previews != 2 || commits != 1 {
		t.Fatalf("镜像升级提交异常: %+v", out)
	}
}

// TestApplicationReleaseProtectsManagedFields 验证混合冲突、非镜像字段和其他资源不会被强制覆盖。
func TestApplicationReleaseProtectsManagedFields(t *testing.T) {
	image := metav1.StatusCause{Type: metav1.CauseTypeFieldManagerConflict, Field: `.spec.template.spec.containers[name="shop"].image`}
	replicas := metav1.StatusCause{Type: metav1.CauseTypeFieldManagerConflict, Field: ".spec.replicas"}
	for _, tc := range []struct {
		kind   string
		causes []metav1.StatusCause
	}{
		{"Deployment", []metav1.StatusCause{replicas}},
		{"Deployment", []metav1.StatusCause{image, replicas}},
		{"Deployment", nil},
		{"StatefulSet", []metav1.StatusCause{image}},
	} {
		ref := ApplicationResourceRef{APIVersion: "apps/v1", Kind: tc.kind, Name: "shop"}
		live := &unstructured.Unstructured{}
		live.SetGroupVersionKind(applicationGVK(ref))
		live.SetNamespace("demo")
		live.SetName(ref.Name)
		live.SetLabels(map[string]string{applicationDeploymentLabel: "20"})
		live.SetUID("uid")
		live.SetResourceVersion("42")
		client := fake.NewSimpleDynamicClient(runtime.NewScheme(), live)
		client.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
			opts := action.(k8stesting.PatchActionImpl).GetPatchOptions()
			if opts.Force != nil && *opts.Force {
				t.Fatalf("强制覆盖了 %s 冲突 %v", tc.kind, tc.causes)
			}
			return true, nil, errors.NewApplyConflict(tc.causes, "conflict")
		})
		c := resource.Client{Dynamic: client, Mapper: resource.NewNamespacedMapper(nil, live.GroupVersionKind())}
		step := applicationReleaseStep{ref: ref, object: live.DeepCopy(), live: live, action: "apply"}
		for _, preview := range []bool{true, false} {
			if err := applyApplicationStep(t.Context(), c, "demo", step, preview); !errors.IsConflict(err) {
				t.Fatalf("未保留字段冲突: %v", err)
			}
		}
	}
}

// TestApplicationReleaseConflictRetry 验证版本冲突后只对身份和归属未变的资源重新提交。
func TestApplicationReleaseConflictRetry(t *testing.T) {
	ref := ApplicationResourceRef{APIVersion: "apps/v1", Kind: "Deployment", Name: "shop"}
	gvk := applicationGVK(ref)
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(gvk)
	obj.SetName(ref.Name)
	obj.SetNamespace("demo")
	obj.SetLabels(map[string]string{applicationDeploymentLabel: "20"})
	step := applicationReleaseStep{ref: ref, object: obj, live: obj.DeepCopy(), action: "apply"}
	step.live.SetUID("original")
	step.live.SetResourceVersion("42")
	for _, tc := range []struct {
		name  string
		uid   types.UID
		owner string
		retry bool
	}{
		{"仅版本变化", "original", "20", true},
		{"资源被重建", "replacement", "20", false},
		{"归属已变更", "original", "30", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := step.live.DeepCopy()
			dynamicClient := fake.NewSimpleDynamicClient(runtime.NewScheme())
			c := resource.Client{Dynamic: dynamicClient, Mapper: resource.NewNamespacedMapper(nil, gvk)}
			dynamicClient.PrependReactor("get", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, current.DeepCopy(), nil
			})
			var versions []string
			dynamicClient.PrependReactor("patch", "deployments", func(action k8stesting.Action) (bool, runtime.Object, error) {
				patch := &unstructured.Unstructured{}
				err := patch.UnmarshalJSON(action.(k8stesting.PatchAction).GetPatch())
				if err != nil {
					t.Fatal(err)
				}
				versions = append(versions, patch.GetResourceVersion())
				if len(versions) == 1 {
					current.SetResourceVersion("43")
					current.SetUID(tc.uid)
					current.SetLabels(map[string]string{applicationDeploymentLabel: tc.owner})
					return true, nil, errors.NewConflict(action.GetResource().GroupResource(), ref.Name, fmt.Errorf("版本过期"))
				}
				return true, current.DeepCopy(), nil
			})
			err := applyApplicationStep(t.Context(), c, obj.GetNamespace(), step, false)
			want := []string{"42"}
			if tc.retry {
				want = append(want, "43")
			}
			if (err == nil) != tc.retry || !slices.Equal(versions, want) {
				t.Fatalf("提交版本 %v，期望 %v，错误 %v", versions, want, err)
			}
		})
	}
}

// TestApplicationReleaseFailureLog 验证服务端能定位冲突字段，同时不记录校验错误中的敏感值。
func TestApplicationReleaseFailureLog(t *testing.T) {
	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	release := ApplicationRelease{ClusterID: 1, DeploymentID: "20", Namespace: "demo"}
	step := applicationReleaseStep{ref: ApplicationResourceRef{Kind: "Deployment", Name: "shop"}, action: "apply"}
	err := errors.NewApplyConflict([]metav1.StatusCause{{Type: metav1.CauseTypeFieldManagerConflict, Field: ".spec.replicas", Message: "conflict with kubectl-scale"}}, "private-detail")
	logApplicationStepFailure(t.Context(), release, step, true, err)
	for _, want := range []string{"dry_run=true", "code=409", "field=.spec.replicas", "kubectl-scale", "deployment_id=20"} {
		if !strings.Contains(buffer.String(), want) {
			t.Fatalf("冲突日志缺少 %s", want)
		}
	}
	step.ref.Kind = "Secret"
	err = &errors.StatusError{ErrStatus: metav1.Status{Code: 422, Reason: metav1.StatusReasonInvalid, Message: "private-detail", Details: &metav1.StatusDetails{
		Causes: []metav1.StatusCause{{Type: metav1.CauseTypeFieldValueInvalid, Field: "data", Message: "private-detail"}},
	}}}
	logApplicationStepFailure(t.Context(), release, step, false, err)
	if !strings.Contains(buffer.String(), "dry_run=false") || !strings.Contains(buffer.String(), "code=422") || strings.Contains(buffer.String(), "private-detail") {
		t.Fatal("提交日志缺少诊断信息或泄露了错误正文")
	}
}

// TestApplicationReleaseKubernetes 验证独立命名空间内的真实集群发布、版本回滚、资源归属和卸载。
func TestApplicationReleaseKubernetes(t *testing.T) {
	path := os.Getenv("KUBE_TEST_KUBECONFIG")
	if path == "" {
		t.Skip("未提供独立 Kubernetes 联调配置")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("无法读取联调配置")
	}
	var config *rest.Config
	config, err = KubeconfigConnection(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	var kube *client.Client
	kube, err = client.New(config)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	namespace := fmt.Sprintf("kube-app-e2e-%d", time.Now().UnixNano())
	_, err = kube.Kubernetes.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		if cleanupErr := kube.Kubernetes.CoreV1().Namespaces().Delete(cleanup, namespace, metav1.DeleteOptions{}); cleanupErr != nil {
			t.Error(cleanupErr)
		}
	})
	mapper := restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(kube.Discovery))
	c := resource.Client{Dynamic: kube.Dynamic, Mapper: mapper}
	release := ApplicationRelease{Namespace: namespace, ApplicationID: "10", DeploymentID: "20", Version: "v1"}
	workload := `---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
spec:
  replicas: 0
  selector:
    matchLabels:
      app: demo
  template:
    metadata:
      labels:
        app: demo
    spec:
      containers:
      - name: app
        image: example.invalid/demo:v1
        ports:
        - containerPort: 8080
---
apiVersion: v1
kind: Service
metadata:
  name: app
spec:
  selector:
    app: demo
  ports:
  - port: 80
    targetPort: 8080
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: app
spec:
  rules:
  - host: application.example.invalid
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: app
            port:
              number: 80
`
	release.Objects, err = ParseApplicationManifest("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: config\ndata:\n  key: one\n  obsolete: remove\n---\napiVersion: v1\nkind: Secret\nmetadata:\n  name: credential\nstringData:\n  key: sample\n" + workload)
	if err != nil {
		t.Fatal(err)
	}
	v1 := release.Objects
	for _, preview := range []bool{true, false} {
		outcome := executeApplicationRelease(ctx, c, release, preview)
		if outcome.Status != 3 {
			t.Fatalf("首次发布失败，预检=%t: %+v", preview, outcome)
		}
	}
	var deployed *appsv1.Deployment
	deployed, err = kube.Kubernetes.AppsV1().Deployments(namespace).Get(ctx, "app", metav1.GetOptions{})
	if err != nil || deployed.Spec.Template.Labels[applicationDeploymentLabel] != "20" {
		t.Fatalf("工作负载部署异常：%v", err)
	}
	var service *corev1.Service
	service, err = kube.Kubernetes.CoreV1().Services(namespace).Get(ctx, "app", metav1.GetOptions{})
	if err != nil || service.Spec.Selector["app"] != "demo" {
		t.Fatalf("应用 Service 部署异常：%v", err)
	}
	var ingress *networkingv1.Ingress
	ingress, err = kube.Kubernetes.NetworkingV1().Ingresses(namespace).Get(ctx, "app", metav1.GetOptions{})
	if err != nil || ingress.Spec.Rules[0].Host != "application.example.invalid" {
		t.Fatalf("应用路由部署异常：%v", err)
	}
	release.Previous = []ApplicationResourceRef{{APIVersion: "v1", Kind: "ConfigMap", Name: "config"}, {APIVersion: "v1", Kind: "Secret", Name: "credential"}, {APIVersion: "apps/v1", Kind: "Deployment", Name: "app"}, {APIVersion: "v1", Kind: "Service", Name: "app"}, {APIVersion: "networking.k8s.io/v1", Kind: "Ingress", Name: "app"}}
	release.Version = "v2"
	release.Objects, err = ParseApplicationManifest("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: config\ndata:\n  key: two\n" + strings.ReplaceAll(workload, "demo:v1", "demo:v2"))
	if err != nil {
		t.Fatal(err)
	}
	outcome := executeApplicationRelease(ctx, c, release, false)
	if outcome.Status != 3 {
		plan, planErr := applicationReleasePlan(release)
		if planErr == nil {
			plan[0].live, planErr = c.Get(ctx, applicationGVK(plan[0].ref), namespace, plan[0].ref.Name)
			if planErr == nil {
				planErr = applyApplicationStep(ctx, c, namespace, plan[0], true)
			}
		}
		t.Fatalf("升级失败: %+v, 预检原因: %v", outcome, planErr)
	}
	var actual *corev1.ConfigMap
	actual, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Get(ctx, "config", metav1.GetOptions{})
	if err != nil || actual.Data["key"] != "two" || actual.Data["obsolete"] != "" {
		t.Fatalf("升级数据异常: %v", err)
	}
	_, err = kube.Kubernetes.CoreV1().Secrets(namespace).Get(ctx, "credential", metav1.GetOptions{})
	if !errors.IsNotFound(err) {
		t.Fatalf("旧版本资源仍然存在: %v", err)
	}
	deployed, err = kube.Kubernetes.AppsV1().Deployments(namespace).Get(ctx, "app", metav1.GetOptions{})
	if err != nil || deployed.Spec.Template.Spec.Containers[0].Image != "example.invalid/demo:v2" {
		t.Fatalf("工作负载升级异常：%v", err)
	}
	release.Previous = append(release.Previous[:1], release.Previous[2:]...)
	release.Version, release.Objects = "v1", v1
	outcome = executeApplicationRelease(ctx, c, release, false)
	if outcome.Status != 3 {
		t.Fatalf("回滚失败: %+v", outcome)
	}
	actual, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Get(ctx, "config", metav1.GetOptions{})
	if err != nil || actual.Data["key"] != "one" {
		t.Fatalf("回滚数据异常: %v", err)
	}
	deployed, err = kube.Kubernetes.AppsV1().Deployments(namespace).Get(ctx, "app", metav1.GetOptions{})
	if err != nil || deployed.Spec.Template.Spec.Containers[0].Image != "example.invalid/demo:v1" {
		t.Fatalf("工作负载回滚异常：%v", err)
	}
	release.DeploymentID = "30"
	outcome = executeApplicationRelease(ctx, c, release, false)
	if outcome.Status != 4 {
		t.Fatalf("其他部署实例的资源没有被拒绝: %+v", outcome)
	}
	release.DeploymentID, release.Objects = "20", nil
	release.Previous = append(release.Previous, ApplicationResourceRef{APIVersion: "v1", Kind: "Secret", Name: "credential"})
	outcome = executeApplicationRelease(ctx, c, release, false)
	if outcome.Status != 3 {
		t.Fatalf("卸载失败: %+v", outcome)
	}
	_, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Get(ctx, "config", metav1.GetOptions{})
	if !errors.IsNotFound(err) {
		t.Fatalf("卸载后资源仍然存在: %v", err)
	}
	_, err = kube.Kubernetes.AppsV1().Deployments(namespace).Get(ctx, "app", metav1.GetOptions{})
	if !errors.IsNotFound(err) {
		t.Fatalf("卸载后 Deployment 仍然存在：%v", err)
	}
	_, err = kube.Kubernetes.CoreV1().Services(namespace).Get(ctx, "app", metav1.GetOptions{})
	if !errors.IsNotFound(err) {
		t.Fatalf("卸载后 Service 仍然存在：%v", err)
	}
	_, err = kube.Kubernetes.NetworkingV1().Ingresses(namespace).Get(ctx, "app", metav1.GetOptions{})
	if !errors.IsNotFound(err) {
		t.Fatalf("卸载后 Ingress 仍然存在：%v", err)
	}
}
