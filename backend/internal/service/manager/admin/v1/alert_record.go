package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// AlertRecordService 提供alert_record管理服务。
type AlertRecordService struct {
	adminv1.UnimplementedAlertRecordServiceServer
	biz *admin.AlertRecordCase
}

// NewAlertRecordService 创建业务服务。
func NewAlertRecordService(biz *admin.AlertRecordCase) *AlertRecordService {
	return &AlertRecordService{biz: biz}
}

// PageAlertRecord 分页查询授权记录。
func (s *AlertRecordService) PageAlertRecord(ctx context.Context, req *adminv1.PageAlertRecordRequest) (*adminv1.PageAlertRecordResponse, error) {
	return s.biz.PageAlertRecord(ctx, req)
}

// GetAlertRecord 查询授权记录详情。
func (s *AlertRecordService) GetAlertRecord(ctx context.Context, req *adminv1.GetAlertRecordRequest) (*adminv1.AlertRecord, error) {
	return s.biz.GetAlertRecord(ctx, req)
}
