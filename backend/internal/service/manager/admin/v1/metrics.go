package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// MetricsService 提供管理端指标服务。
type MetricsService struct {
	adminv1.UnimplementedMetricsServiceServer
	biz *admin.MetricsCase
}

// NewMetricsService 创建指标服务。
func NewMetricsService(biz *admin.MetricsCase) *MetricsService { return &MetricsService{biz: biz} }

// GetMetricTrend 查询授权指标趋势。
func (s *MetricsService) GetMetricTrend(ctx context.Context, req *adminv1.GetMetricTrendRequest) (*adminv1.GetMetricTrendResponse, error) {
	return s.biz.GetMetricTrend(ctx, req)
}
