package task

import (
	"testing"
	"time"

	"github.com/liujitcn/kube-kit/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
)

// TestExecuteWorkloadOperation 验证工作负载版本前置条件及实际重启补丁。
func TestExecuteWorkloadOperation(t *testing.T) {
	gvk := schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"}
	obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "web", "namespace": "demo", "uid": "uid", "resourceVersion": "1"}, "spec": map[string]any{"template": map[string]any{"metadata": map[string]any{}}}}}
	dynamicClient := fake.NewSimpleDynamicClient(runtime.NewScheme(), obj)
	c := resource.Client{Dynamic: dynamicClient, Mapper: resource.NewNamespacedMapper(nil, gvk)}
	operation := WorkloadOperation{Kind: "Deployment", Namespace: "demo", Name: "web", UID: "uid", Version: "old", Action: "restart", StartedAt: time.Now().UTC()}
	outcome := executeWorkloadOperation(t.Context(), c, gvk, operation)
	if outcome.Status != 4 || len(dynamicClient.Actions()) != 1 {
		t.Fatalf("旧版本必须阻止修改: %#v", outcome)
	}
	operation.Version = "1"
	outcome = executeWorkloadOperation(t.Context(), c, gvk, operation)
	if outcome.Status != 3 {
		t.Fatalf("重启请求失败: %#v", outcome)
	}
	live, err := c.Get(t.Context(), gvk, "demo", "web")
	if err != nil {
		t.Fatal(err)
	}
	value, _, err := unstructured.NestedString(live.Object, "spec", "template", "metadata", "annotations", "kubectl.kubernetes.io/restartedAt")
	if err != nil || value != operation.StartedAt.Format(time.RFC3339Nano) {
		t.Fatalf("重启注解错误: %s, %v", value, err)
	}
}
