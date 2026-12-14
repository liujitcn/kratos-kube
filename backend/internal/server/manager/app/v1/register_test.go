package v1

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/liujitcn/kratos-core/data"
	"github.com/liujitcn/kratos-core/resource/biz"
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
		"GET /api/v1/app/kube/alert/{id}",
		"GET /api/v1/app/kube/alerts",
		"GET /api/v1/app/kube/change/{id}",
		"GET /api/v1/app/kube/changes",
		"GET /api/v1/app/kube/clusters",
		"GET /api/v1/app/kube/event/{id}",
		"GET /api/v1/app/kube/events",
		"GET /api/v1/app/kube/metrics/trend",
		"GET /api/v1/app/kube/pod/{id}/logs",
		"GET /api/v1/app/kube/resource/{id}",
		"GET /api/v1/app/kube/resources",
	}
	if !slices.Equal(routes, want) {
		t.Fatalf("移动端 HTTP 路由不匹配：%v", routes)
	}
}

// TestMobileAPIPermissions 确保底座可从 OpenAPI 还原移动端菜单使用的所有 RPC 权限。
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
	var sql []byte
	sql, err = fs.ReadFile(migration.Assets(), "v0.0.1/mysql/default_data_update.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	operations := make(map[string]bool)
	for _, record := range records {
		if !strings.HasPrefix(record.Path, "/api/v1/app/kube/") {
			continue
		}
		if !strings.HasPrefix(record.Operation, "/manager.app.v1.") || !strings.Contains(string(sql), `"`+record.Operation+`"`) {
			t.Errorf("移动端菜单权限与路由不匹配：%s %s", record.Path, record.Operation)
		}
		operations[record.Operation] = true
	}
	if len(operations) != 11 {
		t.Fatalf("移动端注册权限数为 %d，期望 11", len(operations))
	}
}
