package task

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TestHelmDetailProjection 验证实时 Helm 清单和 Values 不暴露任意配置值，并验证发布身份。
func TestHelmDetailProjection(t *testing.T) {
	target := ManifestTarget{Group: "helm.storage", Kind: "HelmRelease", Namespace: "production", Name: "example"}
	record := map[string]any{"name": target.Name, "namespace": target.Namespace, "version": 2, "chart": map[string]any{"metadata": map[string]any{"name": "demo-chart", "version": "1.4.2+build.1", "appVersion": "2.0.1", "description": "private-chart-data"}}, "config": map[string]any{"image": map[string]any{"tag": "private-value"}, "password": "secret-value", "replicaCount": 3}, "manifest": "apiVersion: v1\nkind: Secret\nmetadata:\n  name: demo\ndata:\n  credential: confidential-value\n---\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: example\nspec:\n  template:\n    spec:\n      containers:\n      - name: app\n        env:\n        - name: TOKEN\n          value: private-token\n"}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: target.Namespace, Labels: map[string]string{"owner": "helm", "name": target.Name, "version": "2"}}, Type: corev1.SecretType("helm.sh/release.v1"), Data: map[string][]byte{"release": []byte(base64.StdEncoding.EncodeToString(data))}}
	metadata, err := helmReleaseMetadata(secret, target, 2)
	if err != nil || metadata["chart_name"] != "demo-chart" || metadata["chart_version"] != "1.4.2+build.1" || metadata["app_version"] != "2.0.1" || len(metadata) != 3 {
		t.Fatalf("Helm Chart 版本投影错误: %v, %v", metadata, err)
	}
	var result ResourceManifest
	result, err = helmDetailProjection(secret, target, 2)
	if err != nil {
		t.Fatal(err)
	}
	if result.HelmRevision != "2" || !strings.Contains(result.HelmValuesYAML, "password") || !strings.Contains(result.YAML, "Deployment") || !strings.Contains(result.YAML, "credential") {
		t.Fatalf("Helm 详情投影不完整: %+v", result)
	}
	for _, value := range []string{"private-value", "secret-value", "confidential-value", "private-token"} {
		if strings.Contains(result.YAML, value) || strings.Contains(result.HelmValuesYAML, value) {
			t.Fatal("Helm 投影包含敏感值")
		}
	}
	if _, err = helmDetailProjection(secret, target, 3); err == nil {
		t.Fatal("版本身份不一致的记录应被拒绝")
	}
}
