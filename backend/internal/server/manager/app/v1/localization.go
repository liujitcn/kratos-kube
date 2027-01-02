package v1

import (
	"context"

	"github.com/go-kratos/kratos/v3/log"
	"github.com/go-kratos/kratos/v3/middleware"
	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	systemv1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/system/app/v1"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-kube/backend/internal/i18n"
)

// registerLocalization 仅为底座尚未本地化的只读响应注册翻译。
func (s Services) registerLocalization(use func(string, ...middleware.Middleware)) {
	for _, operation := range []string{
		systemv1.OperationBaseMenuServiceListBaseMenu,
		systemv1.OperationBaseDictServiceGetBaseDict,
		basev1.OperationNotificationServiceListNotificationCategories,
		basev1.OperationNotificationServicePageNotification,
		basev1.OperationNotificationServiceGetNotification,
	} {
		use(operation, s.localizeResponse)
	}
}

// localizeResponse 在底座读写完共用缓存后处理本次响应，避免不同语言的用户串用译文。
func (s Services) localizeResponse(next middleware.Handler) middleware.Handler {
	return func(ctx context.Context, req any) (any, error) {
		reply, err := next(ctx, req)
		if err != nil {
			return nil, err
		}
		locale := biz.LocaleFromContext(ctx)
		if locale == "" {
			return reply, nil
		}
		switch response := reply.(type) {
		case *systemv1.ListBaseMenuResponse:
			ids := make([]int64, 0, len(response.Items))
			for _, menu := range response.Items {
				ids = append(ids, menu.Id)
			}
			var titles map[int64]string
			titles, err = s.Platform.MenuTitles(ctx, locale, ids)
			if err != nil {
				log.Warn("读取移动端菜单译文失败，保留原文", "error", err)
				return reply, nil
			}
			for _, menu := range response.Items {
				if title := titles[menu.Id]; title != "" && menu.Meta != nil {
					menu.Meta.Title = title
				}
			}
		case *systemv1.BaseDictForm:
			var labels map[string]string
			labels, err = s.Platform.DictLabels(ctx, locale, response.Code)
			if err != nil {
				log.Warn("读取移动端字典译文失败，保留原文", "error", err)
				return reply, nil
			}
			for _, item := range response.Items {
				if label := labels[item.Value]; label != "" {
					item.Label = label
				}
			}
		case *basev1.ListNotificationCategoriesResponse:
			for _, category := range response.Categories {
				category.Name = notificationCategory(ctx, category.Name)
			}
		case *basev1.PageNotificationResponse:
			for _, notification := range response.Notifications {
				notification.CategoryName = notificationCategory(ctx, notification.CategoryName)
			}
		case *basev1.NotificationDetail:
			response.CategoryName = notificationCategory(ctx, response.CategoryName)
		}
		return reply, nil
	}
}

// notificationCategory 仅翻译预置分类，保留管理员自定义名称和消息原文。
func notificationCategory(ctx context.Context, name string) string {
	switch name {
	case "系统消息", "安全消息", "任务消息", "业务消息", "审批消息", "AI自动化", "密码找回", "告警消息":
		return i18n.Localize(ctx, name)
	}
	return name
}
