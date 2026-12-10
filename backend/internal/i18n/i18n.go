package i18n

import (
	"context"
	"embed"
	"io/fs"
	"sync"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	corei18n "github.com/liujitcn/kratos-core/resource/i18n"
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

var catalog = sync.OnceValue(func() *corei18n.I18n {
	value, err := corei18n.NewI18n("manager", Assets())
	if err != nil {
		panic(err)
	}
	return value
})

// Localize 根据请求语言翻译业务响应中的固定文案。
func Localize(ctx context.Context, message string) string {
	return catalog().Localize(biz.LocaleFromContext(ctx), "zh-CN", errorsx.MessageKey(message), nil, message)
}
