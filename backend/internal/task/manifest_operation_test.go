package task

import (
	"testing"
)

// TestParseCreateManifest 验证单资源清单、命名空间身份和支持的类型。
func TestParseCreateManifest(t *testing.T) {
	base := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: demo\n"
	for _, tc := range []struct {
		name, manifest string
		valid          bool
	}{
		{"正常", base, true},
		{"不同命名空间", base + "  namespace: other\n", false},
		{"多文档", base + "---\n" + base, false},
		{"已有UID", base + "  uid: existing\n", false},
		{"重复身份", base + "  name: another\n", false},
		{"非部署类型", "apiVersion: v1\nkind: Namespace\nmetadata:\n  name: demo\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obj, _, err := ParseCreateManifest("demo", tc.manifest)
			if (err == nil) != tc.valid {
				t.Fatalf("清单校验结果不符: %v", err)
			}
			if tc.valid && obj.GetNamespace() != "demo" {
				t.Fatal("清单未绑定选择的命名空间")
			}
		})
	}
}
