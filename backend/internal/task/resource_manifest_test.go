package task

import (
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestManifestProjection 验证实时清单仅返回受控字段，不暴露原始配置和注解。
func TestManifestProjection(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Secret", "metadata": map[string]any{"name": "test", "annotations": map[string]any{"raw": "hidden-annotation"}}, "type": "Opaque", "data": map[string]any{"token": "hidden-value"}}}
	result, err := manifestProjection(obj)
	if err != nil || len(result.Keys) != 1 || result.Keys[0].Key != "token" || !strings.Contains(result.YAML, "token") || strings.Contains(result.YAML, "hidden-") {
		t.Fatalf("资源清单脱敏结果异常: %v, %v", result, err)
	}
}
