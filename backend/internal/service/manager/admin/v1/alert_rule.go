package v1

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// AlertRuleService 提供alert_rule管理服务。
type AlertRuleService struct {
	adminv1.UnimplementedAlertRuleServiceServer
	biz *admin.AlertRuleCase
}

// NewAlertRuleService 创建业务服务。
func NewAlertRuleService(biz *admin.AlertRuleCase) *AlertRuleService {
	return &AlertRuleService{biz: biz}
}

// PageAlertRule 分页查询授权记录。
func (s *AlertRuleService) PageAlertRule(ctx context.Context, req *adminv1.PageAlertRuleRequest) (*adminv1.PageAlertRuleResponse, error) {
	return s.biz.PageAlertRule(ctx, req)
}

// GetAlertRule 查询授权记录详情。
func (s *AlertRuleService) GetAlertRule(ctx context.Context, req *adminv1.GetAlertRuleRequest) (*adminv1.AlertRule, error) {
	return s.biz.GetAlertRule(ctx, req)
}

// SaveAlertRule 保存指定项目的告警规则。
func (s *AlertRuleService) SaveAlertRule(ctx context.Context, req *adminv1.SaveAlertRuleRequest) (*adminv1.AlertRule, error) {
	return s.biz.SaveAlertRule(ctx, req)
}

// DeleteAlertRule 删除规则并终止活动告警。
func (s *AlertRuleService) DeleteAlertRule(ctx context.Context, req *adminv1.DeleteAlertRuleRequest) (*emptypb.Empty, error) {
	return s.biz.DeleteAlertRule(ctx, req)
}
