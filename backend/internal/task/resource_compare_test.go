package task

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestResourceCompare 验证配置差异可见且原始配置内容不返回。
func TestResourceCompare(t *testing.T) {
	left := &unstructured.Unstructured{Object: map[string]any{"kind": "ConfigMap", "data": map[string]any{"password": "sensitive-left", "unchanged": "same", "deleted": "x"}}}
	right := &unstructured.Unstructured{Object: map[string]any{"kind": "ConfigMap", "data": map[string]any{"password": "sensitive-right", "unchanged": "same", "added": "y"}}}
	diffs, err := resourceDifferences(left, right)
	if err != nil {
		t.Fatal(err)
	}
	if len(diffs) != 3 {
		t.Fatalf("diffs=%#v", diffs)
	}
	for _, diff := range diffs {
		if diff.Left != "" || diff.Right != "" {
			t.Fatalf("配置内容泄露: %#v", diff)
		}
	}
}
