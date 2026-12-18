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
		"(80201040, 20050000, 1, '', '', 'Layout'", "(80201041, 80201040, 2, 'kube/cluster-status'", "(80201042, 80201040, 2, 'kube/resource-collection'", "'manager/clusters/index'", "'manager/clusters/resource-collection/index'",
		"80201011, 80201012, 80201013, 80201021, 80201022, 80201031, 80201032",
		"JSON_ARRAY_APPEND(`menus`, '$', 20050000)", "WHERE `id` = 80200000",
	} {
		if !strings.Contains(string(data), required) {
			t.Errorf("集群操作权限迁移缺少 %s", required)
		}
	}
}

// TestRouteLevelPageMenuMigration 验证页面级切换项已拆为 base_menu 子菜单。
func TestRouteLevelPageMenuMigration(t *testing.T) {
	data, err := fs.ReadFile(Assets(), "v0.0.1/mysql/default_data.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	update, err := fs.ReadFile(Assets(), "v0.0.1/mysql/default_data_update.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"(80401000, 80400000, 1, '', '', 'Layout'",
		"(80401001, 80401000, 2, 'kube/releases/managed'",
		"(80401050, 80401000, 1, '', '', 'Layout'",
		"(80401051, 80401050, 2, 'kube/releases'",
		"(80401052, 80401050, 2, 'kube/releases/manifest'",
		"(80402000, 80401050, 2, 'kube/helm'",
		"(80403000, 80401050, 2, 'kube/gitops'",
		"(80505000, 80500000, 1, '', '', 'Layout'",
		"(80505001, 80505000, 2, 'kube/alerts'",
		"(80505002, 80505000, 2, 'kube/alerts/rules'",
		"(80505003, 80505000, 2, 'kube/alerts/actions'",
		"(80602000, 80600000, 1, '', '', 'Layout'",
		"(80602001, 80602000, 2, 'kube/upgrade'",
		"(80602002, 80602000, 2, 'kube/upgrade/items'",
	} {
		if !strings.Contains(string(data), required) {
			t.Errorf("默认菜单缺少 %s", required)
		}
	}
	for _, required := range []string{
		"(80308000, 80300000, 1, '', '', 'Layout'",
		"(80308001, 80308000, 2, 'kube/insights'",
		"(80308002, 80308000, 2, 'kube/insights/vulnerabilities'",
		"(80308003, 80308000, 2, 'kube/insights/drift'",
	} {
		if !strings.Contains(string(update), required) {
			t.Errorf("更新菜单缺少 %s", required)
		}
	}
}
