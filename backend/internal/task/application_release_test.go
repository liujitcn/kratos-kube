package task

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/resource"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/restmapper"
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
	if !apierrors.IsNotFound(err) {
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
	if !apierrors.IsNotFound(err) {
		t.Fatalf("卸载后资源仍然存在: %v", err)
	}
	_, err = kube.Kubernetes.AppsV1().Deployments(namespace).Get(ctx, "app", metav1.GetOptions{})
	if !apierrors.IsNotFound(err) {
		t.Fatalf("卸载后 Deployment 仍然存在：%v", err)
	}
	_, err = kube.Kubernetes.CoreV1().Services(namespace).Get(ctx, "app", metav1.GetOptions{})
	if !apierrors.IsNotFound(err) {
		t.Fatalf("卸载后 Service 仍然存在：%v", err)
	}
	_, err = kube.Kubernetes.NetworkingV1().Ingresses(namespace).Get(ctx, "app", metav1.GetOptions{})
	if !apierrors.IsNotFound(err) {
		t.Fatalf("卸载后 Ingress 仍然存在：%v", err)
	}
}
