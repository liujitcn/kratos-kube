package task

import (
	"testing"
)

// TestParseApplicationManifest 验证应用版本多资源清单拆分和身份校验。
func TestParseApplicationManifest(t *testing.T) {
	deployment := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: demo\n"
	service := "apiVersion: v1\nkind: Service\nmetadata:\n  name: demo\n"
	configMap := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: config\n  namespace: demo\n"
	for _, tc := range []struct {
		name, manifest string
		count          int
	}{
		{"多资源", deployment + "---\n" + service + "---\n" + configMap, 3},
		{"列表资源", "apiVersion: v1\nkind: List\nitems:\n- apiVersion: v1\n  kind: Service\n  metadata:\n    name: demo\n- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: config\n", 2},
		{"重复资源", deployment + "---\n" + deployment, 0},
		{"重复跨版本资源", deployment + "---\napiVersion: apps/v2\nkind: Deployment\nmetadata:\n  name: demo\n", 0},
		{"命名空间冲突", configMap + "---\n" + service + "  namespace: other\n", 0},
		{"服务端状态", deployment + "status: {}\n", 0},
		{"重复字段", deployment + "  name: another\n", 0},
		{"空清单", "---\n# 注释\n", 0},
		{"自定义资源", "apiVersion: example.org/v1\nkind: Example\nmetadata:\n  name: demo\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resources, err := ParseApplicationManifest(tc.manifest)
			if tc.count == 0 {
				if err == nil {
					t.Fatal("无效清单应返回错误")
				}
				return
			}
			if err != nil || len(resources) != tc.count {
				t.Fatalf("清单解析结果不符: %v, %d", err, len(resources))
			}
			for _, obj := range resources {
				if obj.GetName() == "" || obj.GetKind() == "" || obj.GetNamespace() != "" {
					t.Fatal("资源身份无效或版本仍绑定命名空间")
				}
			}
		})
	}
}
