package i18n

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"sync"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-core/resource/i18n"
)

//go:embed assets/*.json
var localesData embed.FS

// Assets 返回当前项目的语言文件系统，交由 Core 统一加载。
func Assets() fs.FS {
	value, err := fs.Sub(localesData, "assets")
	if err != nil {
		panic(err)
	}
	return value
}

var catalog = sync.OnceValue(func() *i18n.I18n {
	value, err := i18n.NewI18n("manager", Assets())
	if err != nil {
		panic(err)
	}
	return value
})

// Localize 根据请求语言翻译业务响应中的固定文案。
func Localize(ctx context.Context, message string) string {
	if message == "" {
		return ""
	}
	return catalog().Localize(biz.LocaleFromContext(ctx), "zh-CN", errorsx.MessageKey(message), nil, message)
}

// LocalizeRemovedAPI 从已保存的升级评估中提取版本和迁移说明，不改写未知格式。
func LocalizeRemovedAPI(ctx context.Context, message string) string {
	text, ok := strings.CutPrefix(message, "API 在 Kubernetes ")
	if !ok {
		return message
	}
	version, details, found := strings.Cut(text, " 移除，替代版本 ")
	if !found || version == "" {
		return message
	}
	replacement, note, separated := strings.Cut(details, "。")
	if !separated {
		return message
	}
	if replacement == "" {
		replacement = "—"
	}
	const source = "API 在 Kubernetes {{.Version}} 移除，替代版本 {{.Replacement}}。{{.Note}}"
	return catalog().Localize(biz.LocaleFromContext(ctx), "zh-CN", errorsx.MessageKey(source), map[string]any{
		"Version": version, "Replacement": replacement, "Note": Localize(ctx, note),
	}, message)
}
