package migration

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestMobileMenuNames 验证业务菜单名称符合移动端路由校验契约。
func TestMobileMenuNames(t *testing.T) {
	data, err := fs.ReadFile(Assets(), "v0.0.1/mysql/default_data.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`VALUES \((\d+), \d+, 2, 'app/kube/[^']+', '([^']+)'`)
	menus := pattern.FindAllStringSubmatch(string(data), -1)
	if len(menus) == 0 {
		t.Fatal("未找到移动端 Kubernetes 菜单")
	}
	for _, menu := range menus {
		if !strings.HasPrefix(menu[2], "App") {
			t.Errorf("移动端菜单 %s 的名称 %s 必须以 App 开头", menu[1], menu[2])
		}
	}
}
