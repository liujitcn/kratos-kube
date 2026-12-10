package i18n

import (
	"testing"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	corei18n "github.com/liujitcn/kratos-core/resource/i18n"
)

// TestBusinessMessages 验证业务错误通过 Core 目录返回请求语言的译文。
func TestBusinessMessages(t *testing.T) {
	catalog, err := corei18n.NewI18n("manager", Assets())
	if err != nil {
		t.Fatal(err)
	}
	for locale, expected := range map[string]string{"zh-CN": "集群凭据不可用", "en-US": "Cluster credentials are unavailable", "ja-JP": "クラスターの認証情報を利用できません", "zh-TW": "叢集憑證無法使用"} {
		actual := corei18n.LocalizeError(catalog, locale, "zh-CN", errorsx.InvalidArgument("集群凭据不可用"))
		if errors.FromError(actual).Message != expected {
			t.Errorf("%s 应返回 %q，实际 %v", locale, expected, actual)
		}
		if message := Localize(biz.WithLocale(t.Context(), locale), "集群凭据不可用"); message != expected {
			t.Errorf("%s 响应文案应返回 %q，实际 %q", locale, expected, message)
		}
	}
}
