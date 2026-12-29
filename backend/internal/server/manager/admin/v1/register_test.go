package v1

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/liujitcn/kratos-core/data"
	"github.com/liujitcn/kratos-core/resource/biz"
	"github.com/liujitcn/kratos-kit/transport/mcp"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/openapi"
	"github.com/liujitcn/kratos-kube/backend/migration"
)

// TestAdminMenuPermissions 核对两种方言的接口覆盖、按钮归属和移动端权限边界。
func TestAdminMenuPermissions(t *testing.T) {
	doc, err := fs.ReadFile(openapi.Assets(), "openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var records []*data.APIRecord
	records, err = biz.NewBaseAPICase(nil).OpenAPIDataToBaseAPI(doc)
	if err != nil {
		t.Fatal(err)
	}

	// 菜单初始化按固定列顺序单行写入，使用完整操作名区分同名的移动端接口。
	menu := regexp.MustCompile(` VALUES \(([0-9]+), *([0-9]+), *([123]), *'([^']*)'`)
	operation := regexp.MustCompile(`/manager\.admin\.v1\.\w+/\w+`)
	for _, dialect := range []string{"mysql", "postgres"} {
		var sql []byte
		sql, err = fs.ReadFile(migration.Assets(), "v0.0.1/"+dialect+"/default_data.up.sql")
		if err != nil {
			t.Fatal(err)
		}
		owners := make(map[string][]string)
		parents := make(map[string]string)
		menuIDs := make(map[string]bool)
		for line := range strings.Lines(string(sql)) {
			if !strings.HasPrefix(line, "INSERT ") || !strings.Contains(line, "base_menu") {
				continue
			}
			match := menu.FindStringSubmatch(line)
			if match == nil {
				t.Fatalf("%s 菜单行无法解析：%s", dialect, line)
			}
			if menuIDs[match[1]] {
				t.Errorf("%s 重复的菜单编号 %s", dialect, match[1])
			}
			menuIDs[match[1]] = true
			path := match[4]
			if match[3] == "3" {
				parents[path] = match[2]
			}
			for _, op := range operation.FindAllString(line, -1) {
				if strings.HasPrefix(path, "app/") {
					t.Errorf("%s 移动菜单 %s 关联管理端接口 %s", dialect, path, op)
				}
				owners[op] = append(owners[op], path)
			}
		}
		for _, record := range records {
			if !strings.HasPrefix(record.Operation, "/manager.admin.v1.") {
				continue
			}
			paths := owners[record.Operation]
			if len(paths) == 0 {
				t.Errorf("%s 未关联管理端接口 %s", dialect, record.Operation)
			}
			for _, path := range paths {
				if record.Method != "GET" && parents[path] == "" {
					t.Errorf("%s 接口 %s 必须由按钮授权，当前归属 %s", dialect, record.Operation, path)
				}
			}
		}
		for op, path := range map[string]string{
			adminv1.OperationIssueServiceUpdateIssueHandling:      "kube:issue:handle",
			adminv1.OperationIssueServiceExportIssueContext:       "kube:issue:export",
			adminv1.OperationOperationRecordServiceCreateManifest: "kube:operation:manifest",
			adminv1.OperationTopologyServiceGetTopology:           "manager/topology",
		} {
			if !slices.Equal(owners[op], []string{path}) {
				t.Errorf("%s 接口 %s 应仅关联 %s，实际为 %v", dialect, op, path, owners[op])
			}
		}
		if parents["kube:issue:handle"] != "80101000" || parents["kube:issue:export"] != "80101000" || parents["kube:alert-action:create"] != "80505001" {
			t.Errorf("%s 异常项或告警处理按钮的父菜单不正确", dialect)
		}
	}
}

// TestRegisterMCPReadOnlyCatalog 验证管理端 MCP 目录只注册查询和证据工具。
func TestRegisterMCPReadOnlyCatalog(t *testing.T) {
	server := mcp.NewServer()
	(Services{}).RegisterMCP(server)
	tools := server.MCPServer().ListTools()

	for _, name := range []string{
		"manager_admin_v1_issue_service_page_issue",
		"manager_admin_v1_issue_service_get_issue",
		"manager_admin_v1_issue_service_get_issue_context",
		"manager_admin_v1_resource_info_service_page_resource_info",
		"manager_admin_v1_resource_event_service_page_resource_event",
		"manager_admin_v1_resource_change_service_page_resource_change",
	} {
		if tools[name] == nil {
			t.Fatalf("MCP tool %q is not registered", name)
		}
	}
	for name := range tools {
		if strings.Contains(name, "read_pod_log") || strings.Contains(name, "read_resource_manifest") {
			t.Fatalf("sensitive MCP tool %q must not be in the default catalog", name)
		}
	}
}
