package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// AlertActionService 提供alert_action管理服务。
type AlertActionService struct {
	adminv1.UnimplementedAlertActionServiceServer
	biz *admin.AlertActionCase
}

// NewAlertActionService 创建业务服务。
func NewAlertActionService(biz *admin.AlertActionCase) *AlertActionService {
	return &AlertActionService{biz: biz}
}

// PageAlertAction 分页查询授权记录。
func (s *AlertActionService) PageAlertAction(ctx context.Context, req *adminv1.PageAlertActionRequest) (*adminv1.PageAlertActionResponse, error) {
	return s.biz.PageAlertAction(ctx, req)
}

// GetAlertAction 查询授权记录详情。
func (s *AlertActionService) GetAlertAction(ctx context.Context, req *adminv1.GetAlertActionRequest) (*adminv1.AlertAction, error) {
	return s.biz.GetAlertAction(ctx, req)
}

// CreateAlertAction 处理告警并新增处理记录。
func (s *AlertActionService) CreateAlertAction(ctx context.Context, req *adminv1.CreateAlertActionRequest) (*adminv1.AlertAction, error) {
	return s.biz.CreateAlertAction(ctx, req)
}
