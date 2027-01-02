package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	base "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	bi "github.com/liujitcn/kratos-admin/backend/api/gen/go/bi/admin/v1"
	adminv1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/system/admin/v1"
	"github.com/liujitcn/kratos-core/data"
	"github.com/liujitcn/kratos-core/resource/biz"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
	"github.com/liujitcn/kratos-kube/backend/internal/module"
	"github.com/liujitcn/kratos-kube/backend/internal/openapi"
	adminserver "github.com/liujitcn/kratos-kube/backend/internal/server/manager/admin/v1"
	appserver "github.com/liujitcn/kratos-kube/backend/internal/server/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/migration"
	"google.golang.org/protobuf/encoding/protojson"
)

// TestAppAgentTools 核对移动端工具与底座实际识别的只读接口、两种数据库的菜单授权。
func TestAppAgentTools(t *testing.T) {
	assembly, err := module.NewModules(&adminserver.Services{}, &appserver.Services{}, &admin.ClusterServiceCase{})
	if err != nil {
		t.Fatal(err)
	}
	var spec []byte
	spec, err = fs.ReadFile(openapi.Assets(), "openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var apis []*data.APIRecord
	apis, err = biz.NewBaseAPICase(nil).OpenAPIDataToBaseAPI(spec)
	if err != nil {
		t.Fatal(err)
	}
	allowed := make(map[string]string)
	for _, api := range apis {
		if api.Method == "GET" && strings.HasPrefix(api.Operation, "/manager.app.v1.") && !strings.HasSuffix(api.Operation, "/ReadPodLog") {
			allowed[api.ToolName] = api.Operation
		}
	}
	for _, dialect := range []string{"mysql", "postgres"} {
		var menus []byte
		menus, err = fs.ReadFile(migration.Assets(), "v0.0.1/"+dialect+"/default_data.up.sql")
		if err != nil {
			t.Fatal(err)
		}
		for _, operation := range allowed {
			if !strings.Contains(string(menus), `"`+operation+`"`) {
				t.Errorf("%s 移动端菜单未包含 %s", dialect, operation)
			}
		}
	}
	remaining := maps.Clone(prompts)
	var queryTools []tool.InvokableTool
	queryTools, err = bi.NewBiQueryServiceAgentTools(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range queryTools {
		var info *schema.ToolInfo
		info, err = item.Info(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if remaining[info.Name] == "" {
			t.Errorf("缺少问数提示词 %s", info.Name)
		}
		delete(remaining, info.Name)
	}
	for index, item := range slices.Concat(assembly.AdminAgentTools, assembly.AppAgentTools) {
		var info *schema.ToolInfo
		info, err = item.Info(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if index < len(assembly.AdminAgentTools) {
			if info.Name == module.InputFormToolName {
				continue
			}
			if !strings.HasPrefix(info.Name, adminPrefix) {
				t.Errorf("管理端工具越界 %s", info.Name)
			}
		} else if !strings.HasPrefix(info.Name, appPrefix) {
			t.Errorf("应用端工具越界 %s", info.Name)
		}
		if remaining[info.Name] == "" || utf8.RuneCountInString(remaining[info.Name]) > 2000 {
			t.Errorf("提示词缺失、重复或过长 %s", info.Name)
		}
		delete(remaining, info.Name)
		if !strings.HasPrefix(info.Name, appPrefix) {
			continue
		}
		if allowed[info.Name] == "" {
			t.Errorf("未授权或重复的移动端工具 %s", info.Name)
		}
		delete(allowed, info.Name)
	}
	if len(remaining) != 0 {
		t.Fatalf("存在未注册的工具提示词 %v", slices.Sorted(maps.Keys(remaining)))
	}
	if len(assembly.AppAgentTools) == 0 || len(allowed) != 0 {
		t.Fatalf("移动端只读工具注册不完整 %v", allowed)
	}
}

// TestShortcutBindings 核对快捷入口的唯一标识、终端和只读 API。
func TestShortcutBindings(t *testing.T) {
	raw, err := fs.ReadFile(openapi.Assets(), "openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var apis []*data.APIRecord
	apis, err = biz.NewBaseAPICase(nil).OpenAPIDataToBaseAPI(raw)
	if err != nil {
		t.Fatal(err)
	}
	gets := map[string]bool{biPrefix + "list_bi_sources": true}
	for _, api := range apis {
		gets[api.ToolName] = api.Method == "GET"
	}
	keys := map[string]bool{}
	counts := map[base.Terminal]int{}
	for _, item := range shortcuts {
		prefix := adminPrefix
		if item.terminal == appTerminal {
			prefix = appPrefix
		}
		if keys[item.key] || item.prompt == "" || !gets[item.tool] || prompts[item.tool] == "" || (!strings.HasPrefix(item.tool, prefix) && item.tool != biPrefix+"list_bi_sources") {
			t.Errorf("快捷入口配置无效 %+v", item)
		}
		keys[item.key] = true
		counts[item.terminal]++
	}
	if counts[appTerminal] == 0 || counts[adminTerminal] == 0 {
		t.Fatal("终端缺少快捷入口")
	}
}

// TestMergePrompts 验证商城默认文案修正、保留用户配置和重复安装。
func TestMergePrompts(t *testing.T) {
	item := &base.AiPluginTool{SourceName: appPrefix + "cluster_info_service_list_cluster", Prompts: []string{"集群列表", "商城移动端：集群列表", "商城移动端：自定义说明"}}
	prompt := prompts[item.SourceName]
	want := []string{"集群列表", "集群监控移动端：集群列表", "商城移动端：自定义说明", prompt}
	for range 2 {
		item.Prompts = mergePrompts(item, prompt)
		if !slices.Equal(item.Prompts, want) {
			t.Fatalf("提示词不符 %v", item.Prompts)
		}
	}
}

// TestSourceModels 验证表关联、租户和项目列、敏感字段边界以及缺表保护。
func TestSourceModels(t *testing.T) {
	keys := map[string]string{"base_tenant_project": "qa.base_tenant_project"}
	for _, s := range sources {
		keys[s.table] = "qa." + s.table
	}
	seen := map[string]bool{}
	for _, s := range sources {
		model, err := s.model(keys)
		if err != nil {
			t.Fatal(err)
		}
		if seen[s.code] || model.BaseTable != keys[s.table] || len(model.Measures) == 0 || len(model.Relations) != len(model.Tables)-1 {
			t.Errorf("数据源结构无效 %s", s.code)
		}
		seen[s.code] = true
		for _, table := range model.Tables {
			projectColumn := map[string]string{"qa.cluster_info": "project_id", "qa.issue_info": "project_id", "qa.cluster_service": "project_id", "qa.base_tenant_project": "id"}[table.Key]
			if table.TenantColumn != "tenant_id" || table.ProjectColumn != projectColumn {
				t.Fatalf("%s 隔离列错误 %v", s.code, table)
			}
		}
		for _, d := range model.Dimensions {
			if slices.Contains([]string{"api_server", "credential_id", "message", "summary", "field_diffs", "labels", "evidence", "latest_summary"}, d.Column) {
				t.Errorf("%s 不应公开 %s", s.code, d.Column)
			}
		}
		_, err = s.model(nil)
		if err == nil {
			t.Errorf("%s 缺表时应停止", s.code)
		}
	}
}

// TestSyncPrompts 验证预览、重复执行、脱敏后的展示文案和两个独立工具开关。
func TestSyncPrompts(t *testing.T) {
	const name = appPrefix + "cluster_info_service_list_cluster"
	var writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var err error
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/base/ai/plugin/1/tool":
			var catalog base.ListAiPluginToolResponse
			for key, prompt := range prompts {
				values := []string{prompt}
				if key == name {
					values = []string{"保留的自定义提示"}
					if writes.Load() > 0 {
						values = append(values, prompt)
					}
				}
				catalog.Tools = append(catalog.Tools, &base.AiPluginTool{SourceName: key, State: "discovered", Prompts: values})
			}
			err = json.NewEncoder(w).Encode(&catalog)
		case "GET /api/v1/admin/base/api":
			item := &adminv1.BaseApi{Id: 7, ToolName: name, AgentStatus: 2, McpStatus: 1, ToolPrompts: []string{"界面展示的技术摘要"}}
			err = json.NewEncoder(w).Encode(&adminv1.PageBaseApiResponse{Total: 1, BaseApis: []*adminv1.BaseApi{item}})
		case "PUT /api/v1/admin/base/api/7":
			var payload []byte
			payload, err = io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				return
			}
			var request adminv1.UpdateBaseApiRequest
			err = protojson.Unmarshal(payload, &request)
			if err != nil {
				t.Error(err)
				return
			}
			if request.AgentStatus != 2 || request.McpStatus != 1 || !slices.Equal(request.ToolPrompts, []string{"保留的自定义提示", prompts[name]}) {
				t.Errorf("配置被覆盖 %v", &request)
			}
			writes.Add(1)
			_, err = w.Write([]byte("{}"))
		default:
			t.Errorf("意外请求 %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
		if err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	client, err := khttp.NewClient(t.Context(), khttp.WithEndpoint(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	for i, apply := range []bool{false, true, true} {
		err = syncPrompts(t.Context(), client, apply)
		if err != nil || int(writes.Load()) != min(i, 1) {
			t.Fatalf("第 %d 轮写入次数 %d，错误 %v", i+1, writes.Load(), err)
		}
	}
}
