package v1

import (
	"context"
	"testing"

	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	"github.com/liujitcn/kratos-core/biz"
)

// TestNotificationLocalization 验证分类列表、消息列表和详情译文一致，用户输入保持原样。
func TestNotificationLocalization(t *testing.T) {
	for locale, want := range map[string]string{
		"zh-CN": "告警消息",
		"en-US": "Alerts",
		"ja-JP": "アラート通知",
		"zh-TW": "告警訊息",
	} {
		ctx := biz.WithLocale(t.Context(), locale)
		categories := &basev1.ListNotificationCategoriesResponse{Categories: []*basev1.NotificationCategory{
			{Name: "告警消息"}, {Name: "自定义分类"},
		}}
		page := &basev1.PageNotificationResponse{Notifications: []*basev1.Notification{
			{CategoryName: "告警消息", Title: "告警消息"},
		}}
		detail := &basev1.NotificationDetail{CategoryName: "告警消息", Content: "告警消息"}
		for _, response := range []any{categories, page, detail} {
			handler := Services{}.localizeResponse(func(context.Context, any) (any, error) {
				return response, nil
			})
			_, err := handler(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
		}
		if categories.Categories[0].Name != want || page.Notifications[0].CategoryName != want || detail.CategoryName != want {
			t.Errorf("%s 分类译文不一致，列表 %q，消息 %q，详情 %q", locale, categories.Categories[0].Name, page.Notifications[0].CategoryName, detail.CategoryName)
		}
		if categories.Categories[1].Name != "自定义分类" || page.Notifications[0].Title != "告警消息" || detail.Content != "告警消息" {
			t.Errorf("%s 修改了自定义分类、标题或正文", locale)
		}
	}
}
