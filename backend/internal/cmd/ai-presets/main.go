// Command ai-presets 通过平台管理接口安装当前租户的问数和快捷入口预设。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	khttp "github.com/go-kratos/kratos/v3/transport/http"
	base "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	bi "github.com/liujitcn/kratos-admin/backend/api/gen/go/bi/admin/v1"
	admin "github.com/liujitcn/kratos-admin/backend/api/gen/go/system/admin/v1"
	common "github.com/liujitcn/kratos-core/api/gen/go/common/v1"
)

const (
	adminTerminal = base.Terminal_TERMINAL_ADMIN
	appTerminal   = base.Terminal_TERMINAL_APP
)

// main 默认仅检查差异，显式指定 -apply 后才通过管理接口写入。
func main() {
	endpoint := flag.String("endpoint", "", "后端地址，使用 HTTPS 或本机 HTTP")
	apply := flag.Bool("apply", false, "写入缺失的配置")
	flag.Parse()
	err := run(context.Background(), *endpoint, os.Getenv("KUBE_AI_TOKEN"), *apply)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type authorizedTransport struct {
	origin *url.URL
	token  string
}

// RoundTrip 仅向指定服务发送管理令牌，拒绝重定向。
func (a authorizedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Response != nil || req.URL.Host != a.origin.Host || req.URL.Scheme != a.origin.Scheme {
		return nil, errors.New("管理接口不允许重定向")
	}
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+a.token)
	return http.DefaultTransport.RoundTrip(r)
}

// run 复用底座生成的客户端，按工具策略、数据源、入口的依赖顺序同步。
func run(ctx context.Context, endpoint, token string, apply bool) (err error) {
	var origin *url.URL
	origin, err = url.Parse(endpoint)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || origin.Path != "" && origin.Path != "/" {
		return errors.New("请用 -endpoint 指定后端服务根地址")
	}
	localHTTP := origin.Scheme == "http" && slices.Contains([]string{"127.0.0.1", "::1", "localhost"}, origin.Hostname())
	if origin.Scheme != "https" && !localHTTP {
		return errors.New("请用 -endpoint 指定 HTTPS 或本机 HTTP 服务根地址")
	}
	if token == "" {
		return errors.New("请通过 KUBE_AI_TOKEN 提供平台管理员访问令牌")
	}
	var client *khttp.Client
	client, err = khttp.NewClient(ctx, khttp.WithEndpoint(endpoint), khttp.WithTimeout(30*time.Second), khttp.WithTransport(authorizedTransport{origin, token}))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, client.Close()) }()
	if !apply {
		fmt.Println("预览模式，本次不会写入。加 -apply 执行。")
	}
	err = syncPrompts(ctx, client, apply)
	if err != nil {
		return err
	}
	err = syncSources(ctx, bi.NewBiSourceServiceHTTPClient(client), apply)
	if err != nil {
		return err
	}
	return syncShortcuts(ctx, admin.NewAiShortcutServiceHTTPClient(client), apply)
}

// syncPrompts 用内置插件的原始提示词合并预设。接口管理的展示文案可能已被国际化或替换为技术摘要。
func syncPrompts(ctx context.Context, client *khttp.Client, apply bool) error {
	// 底座生成客户端会把 plugin_id 放入查询串，按已发布路径显式指定内置插件编号。
	var list base.ListAiPluginToolResponse
	err := client.Invoke(ctx, http.MethodGet, "/api/v1/base/ai/plugin/1/tool?terminal=2", nil, &list)
	if err != nil {
		return fmt.Errorf("读取内置工具: %w", err)
	}
	seen := make(map[string]bool)
	var pending []*base.AiPluginTool
	for _, item := range list.Tools {
		prompt, ok := prompts[item.SourceName]
		if !ok || item.State != "discovered" {
			continue
		}
		seen[item.SourceName] = true
		values := mergePrompts(item, prompt)
		if slices.Equal(values, item.Prompts) {
			continue
		}
		if len(values) > 10 {
			return fmt.Errorf("%s 提示词已满，请在平台核对后再同步", item.SourceName)
		}
		item.Prompts = values
		pending = append(pending, item)
	}
	for name := range prompts {
		if !seen[name] {
			return fmt.Errorf("缺少工具 %s，请确认新版后端已完成工具同步", name)
		}
	}
	fmt.Printf("工具提示词待补充 %d 条，已存在 %d 条\n", len(pending), len(prompts)-len(pending))
	if !apply {
		return nil
	}
	apis := admin.NewBaseApiServiceHTTPClient(client)
	for _, item := range pending {
		err = updateTool(ctx, apis, item)
		if err != nil {
			return fmt.Errorf("写入工具 %s 的提示词: %w", item.SourceName, err)
		}
	}
	return nil
}

// mergePrompts 纠正底座按接口描述自动生成的商城标签，保留管理员的其他提示。
func mergePrompts(tool *base.AiPluginTool, prompt string) []string {
	values := slices.Clone(tool.Prompts)
	if strings.HasPrefix(tool.SourceName, appPrefix) {
		for i, value := range values {
			if desc, ok := strings.CutPrefix(value, "商城移动端："); ok && slices.Contains(values, desc) {
				values[i] = "集群监控移动端：" + desc
			}
		}
	}
	if !slices.Contains(values, prompt) {
		values = append(values, prompt)
	}
	return values
}

// updateTool 用接口编辑 API 原样保留两个开关，并由底座在事务提交后刷新工具缓存。
func updateTool(ctx context.Context, client admin.BaseApiServiceHTTPClient, tool *base.AiPluginTool) error {
	list, err := client.PageBaseApi(ctx, &admin.PageBaseApiRequest{ToolName: &tool.SourceName, PageNum: 1, PageSize: 100})
	if err != nil {
		return err
	}
	var match *admin.BaseApi
	for _, item := range list.BaseApis {
		if item.ToolName != tool.SourceName {
			continue
		}
		if match != nil || (item.AgentStatus == common.Status_STATUS_ENABLE) != tool.Allowed {
			return errors.New("接口重复或工具状态已变化，请重新核对")
		}
		match = item
	}
	if match == nil || list.Total > 100 {
		return errors.New("未能唯一定位接口")
	}
	_, err = client.UpdateBaseApi(ctx, &admin.UpdateBaseApiRequest{Id: match.Id, ToolPrompts: tool.Prompts, McpStatus: match.McpStatus, AgentStatus: match.AgentStatus})
	return err
}

// syncShortcuts 按终端检查当前可选工具，不替换用户自行修改或停用的入口。
func syncShortcuts(ctx context.Context, client admin.AiShortcutServiceHTTPClient, apply bool) error {
	var err error
	existing := make(map[string]bool)
	for page := int64(1); ; page++ {
		var result *admin.PageAiShortcutResponse
		result, err = client.PageAiShortcut(ctx, &admin.PageAiShortcutRequest{PageNum: page, PageSize: 100, ShortcutKey: "kube_"})
		if err != nil {
			return fmt.Errorf("读取快捷入口: %w", err)
		}
		for _, item := range result.Shortcuts {
			existing[item.ShortcutKey] = true
		}
		if page*100 >= int64(result.Total) {
			break
		}
	}
	for _, terminal := range []base.Terminal{adminTerminal, appTerminal} {
		var options *admin.OptionAiShortcutToolResponse
		options, err = client.OptionAiShortcutTool(ctx, &admin.OptionAiShortcutToolRequest{Terminal: terminal})
		if err != nil {
			return fmt.Errorf("读取 %s 工具选项: %w", terminal, err)
		}
		for _, item := range shortcuts {
			if item.terminal != terminal || existing[item.key] {
				continue
			}
			if !slices.ContainsFunc(options.Tools, func(t *admin.AiShortcutToolOption) bool { return t.ToolName == item.tool }) {
				fmt.Printf("跳过 %s，当前终端无可用工具 %s\n", item.key, item.tool)
				continue
			}
			fmt.Println("新增快捷入口", item.key, item.title)
			if !apply {
				continue
			}
			form := &admin.AiShortcutForm{
				ShortcutKey: item.key, Title: item.title, Terminal: terminal, Sort: item.sort, Status: common.Status_STATUS_ENABLE,
				SourceType: admin.AiShortcutSourceType_AI_SHORTCUT_SOURCE_TYPE_API, ToolName: item.tool,
				GroupName: item.group, Prompt: item.prompt + shortcutBoundary,
			}
			_, err = client.CreateAiShortcut(ctx, &admin.CreateAiShortcutRequest{Shortcut: form})
			if err != nil {
				return fmt.Errorf("创建快捷入口 %s: %w", item.key, err)
			}
		}
	}
	return nil
}
