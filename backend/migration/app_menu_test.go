package migration

import (
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestMobileMenuNames 验证业务菜单名称符合移动端路由校验契约。
func TestMobileMenuNames(t *testing.T) {
	data, err := fs.ReadFile(Assets(), "v0.0.1/mysql/default_data.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`VALUES \((\d+), \d+, 2, 'app/manager/[^']+', '([^']+)'`)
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
		"`parent_id` = 20050000, `type` = 2, `path` = 'manager/namespaces'",
		"`parent_id` = 20050000, `type` = 2, `path` = 'manager/nodes'",
		"(80201040, 20050000, 1, '', '', 'Layout'", "(80201041, 80201040, 2, 'manager/cluster-status'", "(80201042, 80201040, 2, 'manager/resource-collection'", "'manager/clusters/index'", "'manager/clusters/resource-collection/index'",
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
		"(80401001, 80400000, 2, 'manager/releases/managed'",
		"(80401050, 80400000, 1, '', '', 'Layout'",
		"(80401051, 80401050, 2, 'manager/releases'",
		"(80401052, 80401050, 2, 'manager/releases/manifest'",
		"(80402000, 80401050, 2, 'manager/helm'",
		"(80403000, 80401050, 2, 'manager/gitops'",
		"(80505000, 80500000, 1, '', '', 'Layout'",
		"(80505001, 80505000, 2, 'manager/alerts'",
		"(80505002, 80505000, 2, 'manager/alerts/rules'",
		"(80505003, 80505000, 2, 'manager/alerts/actions'",
		"(80602000, 80600000, 1, '', '', 'Layout'",
		"(80602001, 80602000, 2, 'manager/upgrade'",
		"(80602002, 80602000, 2, 'manager/upgrade/items'",
	} {
		if !strings.Contains(string(data), required) {
			t.Errorf("默认菜单缺少 %s", required)
		}
	}
	for _, required := range []string{
		"(80308000, 80300000, 1, '', '', 'Layout'",
		"(80308001, 80308000, 2, 'manager/insights'",
		"(80308002, 80308000, 2, 'manager/insights/vulnerabilities'",
		"(80308003, 80308000, 2, 'manager/insights/drift'",
	} {
		if !strings.Contains(string(update), required) {
			t.Errorf("更新菜单缺少 %s", required)
		}
	}
	for _, required := range []string{
		"JSON_SET(`meta`, '$.title', '应用管理')",
		"WHERE `id` = 80401000 AND `deleted_at` = 0",
		"`parent_id` = 80400000, `type` = 2",
		"JSON_SET(`meta`, '$.title', '平台托管应用')",
		"`parent_id` = 80400000, `type` = 1, `path` = '', `name` = '', `component` = 'Layout'",
		"`meta` = '{\"icon\":\"Box\",\"title\":\"集群发现应用\",\"always_show\":true}'",
		"`parent_id` = 80401050, `type` = 2, `status` = 1",
		"WHERE `id` = 80401051 AND `deleted_at` = 0",
		"WHERE `id` = 80401050 AND `deleted_at` = 0",
		"WHERE `id` IN (80401052, 80402000, 80403000) AND `deleted_at` = 0",
		"WHERE `id` = 80401011 AND `deleted_at` = 0",
		"WHERE `id` IN (80401012, 80401013, 80401014) AND `deleted_at` = 0",
	} {
		if !strings.Contains(string(update), required) {
			t.Errorf("应用管理菜单迁移缺少 %s", required)
		}
	}
}

// TestMenuDepthConstraint 验证可见菜单最多三级，第四级只能是按钮权限。
func TestMenuDepthConstraint(t *testing.T) {
	data, err := fs.ReadFile(Assets(), "v0.0.1/mysql/default_data.up.sql")
	if err != nil {
		t.Fatal(err)
	}

	type menu struct {
		id     int
		parent int
		typeID int
	}
	pattern := regexp.MustCompile(`VALUES \((\d+),\s*(\d+),\s*(\d+),`)
	menus := make(map[int]menu)
	for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
		var id, parent, typeID int
		id, err = strconv.Atoi(match[1])
		if err != nil {
			t.Fatalf("解析菜单编号 %q 失败: %v", match[1], err)
		}
		parent, err = strconv.Atoi(match[2])
		if err != nil {
			t.Fatalf("解析父菜单编号 %q 失败: %v", match[2], err)
		}
		typeID, err = strconv.Atoi(match[3])
		if err != nil {
			t.Fatalf("解析菜单类型 %q 失败: %v", match[3], err)
		}
		menus[id] = menu{id: id, parent: parent, typeID: typeID}
	}

	for _, current := range menus {
		depth := 1
		visited := map[int]bool{current.id: true}
		parentID := current.parent
		for parentID != 0 {
			parent, ok := menus[parentID]
			if !ok || visited[parent.id] {
				break
			}
			visited[parent.id] = true
			depth++
			parentID = parent.parent
		}

		if depth > 4 || (depth == 4 && current.typeID != 3) {
			t.Errorf("菜单 %d 层级为 %d，要求最多三级菜单且第四级只能是按钮", current.id, depth)
		}
	}
}
