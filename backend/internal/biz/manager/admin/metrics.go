package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
)

// MetricsCase 提供管理端监控指标查询。
type MetricsCase struct {
	*biz.BaseCase
	metrics *app.MetricsCase
}

// NewMetricsCase 创建管理端指标业务。
func NewMetricsCase(
	baseCase *biz.BaseCase,
	metrics *app.MetricsCase,
) *MetricsCase {
	return &MetricsCase{
		BaseCase: baseCase,
		metrics:  metrics,
	}
}

// GetMetricTrend 查询当前身份授权集群的固定指标趋势。
func (s *MetricsCase) GetMetricTrend(ctx context.Context, req *adminv1.GetMetricTrendRequest) (*adminv1.GetMetricTrendResponse, error) {
	result, err := s.metrics.GetMetricTrend(ctx, &appv1.GetMetricTrendRequest{ClusterId: req.ClusterId, Hours: req.Hours, ResourceId: req.ResourceId})
	if err != nil {
		return nil, err
	}
	return &adminv1.GetMetricTrendResponse{Series: result.Series}, nil
}
