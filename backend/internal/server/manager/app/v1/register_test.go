package v1

import (
	"bytes"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/liujitcn/kratos-core/data"
	"github.com/liujitcn/kratos-core/resource/biz"
	"github.com/liujitcn/kratos-kit/transport/mcp"
	"github.com/liujitcn/kratos-kube/backend/internal/openapi"
	"github.com/liujitcn/kratos-kube/backend/migration"
)

// TestMobileHTTPRoutes 校验移动端实际注册的只读接口与宿主 API 前缀一致。
func TestMobileHTTPRoutes(t *testing.T) {
	server := http.NewServer()
	Services{}.RegisterHTTP(server)
	var routes []string
	err := server.WalkRoute(func(route http.RouteInfo) error {
		routes = append(routes, route.Method+" "+route.Path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(routes)
	want := []string{
		"GET /api/v1/app/manager/alert/{id}",
		"GET /api/v1/app/manager/alerts",
		"GET /api/v1/app/manager/change/{id}",
		"GET /api/v1/app/manager/changes",
		"GET /api/v1/app/manager/clusters",
		"GET /api/v1/app/manager/event/{id}",
		"GET /api/v1/app/manager/events",
		"GET /api/v1/app/manager/issue/{id}",
		"GET /api/v1/app/manager/issues",
		"GET /api/v1/app/manager/metrics/trend",
		"GET /api/v1/app/manager/pod/{id}/logs",
		"GET /api/v1/app/manager/resource/{id}",
		"GET /api/v1/app/manager/resources",
	}
	if !slices.Equal(routes, want) {
		t.Fatalf("移动端 HTTP 路由不匹配：%v", routes)
	}
}

// TestMobileAPIPermissions 校验两种数据库的移动端菜单和首页授权与 OpenAPI 操作一致。
func TestMobileAPIPermissions(t *testing.T) {
	doc, err := fs.ReadFile(openapi.Assets(), "openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var records []*data.APIRecord
	records, err = biz.NewBaseAPICase(nil).OpenAPIDataToBaseAPI(doc)
	if err != nil {
		t.Fatal(err)
	}
	operations := make(map[string]string)
	for _, record := range records {
		if !strings.HasPrefix(record.Path, "/api/v1/app/manager/") {
			continue
		}
		if !strings.HasPrefix(record.Operation, "/manager.app.v1.") {
			t.Errorf("移动端菜单权限与路由不匹配：%s %s", record.Path, record.Operation)
		}
		operations[record.Operation] = record.Path
	}
	if len(operations) != 13 {
		t.Fatalf("移动端注册权限数为 %d，期望 13", len(operations))
	}

	for _, dialect := range []string{"mysql", "postgres"} {
		dir := "v0.0.1/" + dialect + "/"
		issues := mobileMenuSQL(t, dir+"default_data.up.sql", "AppIssues")
		home := mobileMenuSQL(t, dir+"default_data_update.up.sql", "AppHome")
		for operation, path := range operations {
			permission := []byte(`"` + operation + `"`)
			// 异常项查询由业务菜单授权，底座首页只需要通用监控接口。
			wantHome := !strings.HasPrefix(operation, "/manager.app.v1.IssueService/")
			if !wantHome && !bytes.Contains(issues, permission) {
				t.Errorf("%s AppIssues 缺少权限：%s %s", dialect, path, operation)
			}
			if bytes.Contains(home, permission) != wantHome {
				t.Errorf("%s AppHome 权限不匹配：%s %s，期望授权 %t", dialect, path, operation, wantHome)
			}
		}
	}
}

// TestMobileMCPReadOnlyCatalog 验证移动端 MCP 只暴露 Issue 摘要查询工具。
func TestMobileMCPReadOnlyCatalog(t *testing.T) {
	server := mcp.NewServer()
	(Services{}).RegisterMCP(server)
	tools := server.MCPServer().ListTools()

	for _, name := range []string{
		"manager_app_v1_issue_service_list_issue",
		"manager_app_v1_issue_service_get_issue",
	} {
		if tools[name] == nil {
			t.Fatalf("MCP tool %q is not registered", name)
		}
	}
	if len(tools) != 2 {
		t.Fatalf("移动端 MCP 工具数为 %d，期望 2", len(tools))
	}
	for name := range tools {
		if strings.Contains(name, "read_pod_log") || strings.Contains(name, "read_resource_manifest") {
			t.Fatalf("sensitive MCP tool %q must not be in the mobile catalog", name)
		}
	}
}

// mobileMenuSQL 按迁移脚本每条语句独占一行的约定定位菜单，避免其他菜单的授权掩盖缺失项。
func mobileMenuSQL(t *testing.T, path, name string) []byte {
	t.Helper()
	sql, err := fs.ReadFile(migration.Assets(), path)
	if err != nil {
		t.Fatal(err)
	}
	for line := range bytes.Lines(sql) {
		if bytes.Contains(line, []byte("base_menu")) && bytes.Contains(line, []byte("'"+name+"'")) {
			return line
		}
	}
	t.Fatalf("%s 中未找到菜单 %s", path, name)
	return nil
}
