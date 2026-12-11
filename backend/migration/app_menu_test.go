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

// TestClusterOperationMenuMigration 验证集群管理独立菜单、子页面及接入配置按钮授权。
func TestClusterOperationMenuMigration(t *testing.T) {
	data, err := fs.ReadFile(Assets(), "v0.0.1/mysql/tenant_cluster_operations.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"`parent_id` = 0, `sort` = 31", "WHERE `id` = 20050000", "`sort` = 32", "WHERE `id` = 80300000",
		"`parent_id` = 20050100, `type` = 3, `path` = 'kube:cluster:connection'",
		"`parent_id` = 20050000, `type` = 2, `path` = 'kube/namespaces'",
		"`parent_id` = 20050000, `type` = 2, `path` = 'kube/nodes'",
		"(80201040, 20050000, 2, 'kube/cluster-status'", "'manager/kube/clusters/index'",
		"80201011, 80201012, 80201013, 80201021, 80201022, 80201031, 80201032",
		"JSON_ARRAY_APPEND(`menus`, '$', 20050000)", "WHERE `id` = 80200000",
	} {
		if !strings.Contains(string(data), required) {
			t.Errorf("集群操作权限迁移缺少 %s", required)
		}
	}
}
