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

// TestDeliverySourceType 验证交付来源使用稳定的领域名称，而不是原始 API 组。
func TestDeliverySourceType(t *testing.T) {
	for _, item := range []struct {
		group, kind, want string
	}{
		{"argoproj.io", "Application", "argo_application"},
		{"kustomize.toolkit.fluxcd.io", "Kustomization", "flux_kustomization"},
		{"helm.toolkit.fluxcd.io", "HelmRelease", "flux_helm_release"},
		{"helm.storage", "HelmRelease", "helm_release"},
	} {
		if got := deliverySourceType(item.group, item.kind); got != item.want {
			t.Errorf("%s/%s = %q，期望 %q", item.group, item.kind, got, item.want)
		}
	}
}

// TestVulnerabilitySummaryImage 验证漏洞镜像优先保留 repository:tag，且只保留脱敏字段。
func TestVulnerabilitySummaryImage(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "aquasecurity.github.io/v1", "kind": "VulnerabilityReport",
		"report": map[string]any{
			"artifact":        map[string]any{"repository": "registry.example/app", "tag": "v1"},
			"scanner":         map[string]any{"name": "Trivy", "version": "0.60"},
			"vulnerabilities": []any{map[string]any{"vulnerabilityID": "CVE-2026-0001", "pkgName": "openssl", "installedVersion": "1", "fixedVersion": "2", "severity": "HIGH", "title": "private"}},
		},
	}}
	_, _, fields := resourceSummary(obj, resourceObservation{})
	if fields["vulnerability_image"] != "registry.example/app:v1" {
		t.Fatalf("镜像地址错误: %v", fields["vulnerability_image"])
	}
	items, ok := fields["vulnerability_items"].([]map[string]string)
	if !ok || len(items) != 1 || items[0]["vulnerability_id"] != "CVE-2026-0001" || items[0]["title"] != "" {
		t.Fatalf("漏洞字段未正确脱敏: %#v", fields["vulnerability_items"])
	}
}
