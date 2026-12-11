package v1

import (
	"context"

	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
)

// AlertRecordService 提供alert_record业务接口。
type AlertRecordService struct {
	appv1.UnimplementedAlertRecordServiceServer
	query *app.AlertRecordCase
}

// NewAlertRecordService 创建业务服务。
func NewAlertRecordService(query *app.AlertRecordCase) *AlertRecordService {
	return &AlertRecordService{query: query}
}

// ListAlert 查询授权告警列表。
func (s *AlertRecordService) ListAlert(ctx context.Context, req *appv1.ListAlertRequest) (*appv1.ListAlertResponse, error) {
	return s.query.ListAlert(ctx, req)
}

// GetAlert 查询授权告警详情。
func (s *AlertRecordService) GetAlert(ctx context.Context, req *appv1.GetAlertRequest) (*appv1.GetAlertResponse, error) {
	return s.query.GetAlert(ctx, req)
}
