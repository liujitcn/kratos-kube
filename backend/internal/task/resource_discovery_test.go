package task

import (
	"testing"

	"github.com/liujitcn/kube-kit/inventory"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// TestCustomResourceSelections 验证 CRD 只采集一个已启用版本，避免重复采集内置交付类型。
func TestCustomResourceSelections(t *testing.T) {
	definitions := []*unstructured.Unstructured{{Object: map[string]any{
		"apiVersion": "apiextensions.k8s.io/v1", "kind": "CustomResourceDefinition",
		"spec": map[string]any{"group": "example.test", "names": map[string]any{"kind": "Widget", "plural": "widgets"}, "scope": "Namespaced", "versions": []any{
			map[string]any{"name": "v1", "served": true, "storage": false}, map[string]any{"name": "v2", "served": true, "storage": true},
		}}, "status": map[string]any{"conditions": []any{map[string]any{"type": "Established", "status": "True"}}},
	}}, {Object: map[string]any{
		"apiVersion": "apiextensions.k8s.io/v1", "kind": "CustomResourceDefinition",
		"spec":   map[string]any{"group": "argoproj.io", "names": map[string]any{"kind": "Application", "plural": "applications"}, "scope": "Namespaced", "versions": []any{map[string]any{"name": "v1alpha1", "served": true, "storage": true}}},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "Established", "status": "True"}}},
	}}}
	selections := customResourceSelections(definitions, []inventory.Selection{{Resource: inventory.Resource{Kind: "Application", GVR: schema.GroupVersionResource{Group: "argoproj.io", Resource: "applications", Version: "v1alpha1"}}}})
	if len(selections) != 1 || selections[0].Resource.GVR != (schema.GroupVersionResource{Group: "example.test", Version: "v2", Resource: "widgets"}) || !selections[0].Resource.Namespaced || selections[0].Resource.Kind != "Widget" {
		t.Fatalf("CRD 采集选择错误: %v", selections)
	}
}

// TestCustomKindIdentity 验证同名自定义类型不会被归入内置工作负载或读取专属字段。
func TestCustomKindIdentity(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "example.test/v1", "kind": "Deployment", "metadata": map[string]any{"name": "custom"}, "spec": map[string]any{"replicas": int64(3)}}}
	if resourceCategory(obj.GroupVersionKind().Group, obj.GetKind()) != 7 {
		t.Fatal("自定义 Deployment 应属于自定义资源分类")
	}
	state, _, fields := resourceSummary(obj, resourceObservation{})
	if state != 7 || fields["desired_replicas"] != nil {
		t.Fatalf("自定义资源误用内置摘要: %d, %v", state, fields)
	}
}
