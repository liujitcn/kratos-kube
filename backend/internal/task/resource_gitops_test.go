package task

import (
	"encoding/json"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestGitOpsSummary 验证控制器报告的同步历史和资源差异仅包含观测字段。
func TestGitOpsSummary(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "argoproj.io/v1alpha1", "kind": "Application", "metadata": map[string]any{"name": "demo"},
		"status": map[string]any{
			"sync":    map[string]any{"status": "OutOfSync", "revision": "abc"},
			"health":  map[string]any{"status": "Healthy"},
			"history": []any{map[string]any{"revision": "abc", "deployedAt": "2026-12-08T01:00:00Z", "source": map[string]any{"other": "private"}}},
			"resources": []any{
				map[string]any{"group": "apps", "kind": "Deployment", "namespace": "demo", "name": "web", "status": "OutOfSync", "health": map[string]any{"status": "Healthy", "message": "private"}},
				map[string]any{"kind": "Service", "name": "web", "status": "Synced"},
			},
		},
	}}
	status, _, fields := resourceSummary(obj, resourceObservation{})
	if status != 1 || fields["phase"] != "OutOfSync" || fields["revision"] != "abc" {
		t.Fatalf("同步概况错误: %v", fields)
	}
	raw, err := json.Marshal(fields)
	if err != nil || !strings.Contains(string(raw), `"version_history":[{"created_at":"2026-12-08T01:00:00Z","status":"Succeeded","version":"abc"}]`) || !strings.Contains(string(raw), `"drifted_resources":[{"group":"apps","kind":"Deployment","name":"web","namespace":"demo","status":"OutOfSync"}]`) || strings.Contains(string(raw), "private") {
		t.Fatalf("同步历史或差异错误: %s, %v", raw, err)
	}
}
