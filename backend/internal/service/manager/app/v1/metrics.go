package v1

import (
	"context"

	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
)

// MetricsService 提供metrics业务接口。
type MetricsService struct {
	appv1.UnimplementedMetricsServiceServer
	query *app.MetricsCase
}

// NewMetricsService 创建业务服务。
func NewMetricsService(query *app.MetricsCase) *MetricsService { return &MetricsService{query: query} }

// GetMetricTrend 查询授权集群指标趋势。
func (s *MetricsService) GetMetricTrend(ctx context.Context, req *appv1.GetMetricTrendRequest) (*appv1.GetMetricTrendResponse, error) {
	return s.query.GetMetricTrend(ctx, req)
}
