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

// TestKubernetesAiShortcutMigration 验证顶部 AI 助手包含 Kubernetes 查询与受控运维快捷入口。
func TestKubernetesAiShortcutMigration(t *testing.T) {
	data, err := fs.ReadFile(Assets(), "v0.0.2/mysql/default_data_update.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, required := range []string{
		"kubernetes-cluster-overview",
		"kubernetes-recent-issues",
		"kubernetes-workload-diagnosis",
		"kubernetes-workload-operation",
		"kubernetes-application-deploy",
		"集群健康概览",
		"最近异常项",
		"工作负载排查",
		"扩缩容或重启",
		"YAML 部署应用",
		"禁止直接执行部署",
		"只有我明确确认后，才调用受控操作工具执行",
		"manager_admin_v1_cluster_service_service_page_cluster_service",
		"manager_admin_v1_cluster_service_service_preview_cluster_service_manifest",
		"manager_admin_v1_cluster_service_service_save_cluster_service",
		"manager_admin_v1_cluster_service_service_save_cluster_service_version",
		"manager_admin_v1_cluster_service_service_publish_cluster_service_version",
		"manager_admin_v1_cluster_service_service_preview_cluster_service_release",
		"manager_admin_v1_cluster_service_service_run_cluster_service_release",
		"manager_admin_ai_request_input_form",
		"/manager.admin.v1.AiAssistantService/RequestInputForm",
		"只负责向用户展示结构化输入表单，不执行任何 Kubernetes 或其他业务写操作",
		"expected_plan_digest",
		"JSON_CONTAINS(api.`tool_prompts`, JSON_QUOTE(seed.`prompt`)) = 0",
	} {
		if !strings.Contains(content, required) {
			t.Errorf("AI 助手快捷入口迁移缺少 %s", required)
		}
	}

	insertCount := 0
	updateCount := 0
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "INSERT IGNORE INTO") {
			insertCount++
			if !strings.Contains(line, "VALUES") || !strings.HasSuffix(line, ";") {
				t.Errorf("快捷入口 SQL 必须在一行内完成: %s", line)
			}
		}
		if strings.HasPrefix(line, "UPDATE `base_api`") {
			updateCount++
			if !strings.HasSuffix(line, ";") {
				t.Errorf("工具提示词 SQL 必须在一行内完成: %s", line)
			}
		}
	}
	if insertCount != 5 {
		t.Fatalf("快捷入口 SQL 数量为 %d，期望 5 条", insertCount)
	}
	if updateCount != 11 {
		t.Fatalf("工具提示词更新 SQL 数量为 %d，期望 11 条", updateCount)
	}
	if !strings.Contains(content, "INSERT INTO `base_api`") || !strings.Contains(content, "WHERE NOT EXISTS (SELECT 1 FROM `base_api`") {
		t.Fatal("表单工具必须使用幂等 base_api 插入 SQL")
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
