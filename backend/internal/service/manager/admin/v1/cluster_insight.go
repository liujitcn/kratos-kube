package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// ClusterInsightService 提供 集群洞察 可选数据源洞察查询服务。
type ClusterInsightService struct {
	adminv1.UnimplementedClusterInsightServiceServer
	biz *admin.ClusterInsightCase
}

// NewClusterInsightService 创建 集群洞察 可选数据源洞察查询服务。
func NewClusterInsightService(biz *admin.ClusterInsightCase) *ClusterInsightService {
	return &ClusterInsightService{biz: biz}
}

// PageTrafficEdge 分页查询时间窗口内的服务流量边。
func (s *ClusterInsightService) PageTrafficEdge(ctx context.Context, req *adminv1.PageTrafficEdgeRequest) (*adminv1.PageTrafficEdgeResponse, error) {
	return s.biz.PageTrafficEdge(ctx, req)
}

// PageVulnerability 分页查询镜像和工作负载漏洞结果。
func (s *ClusterInsightService) PageVulnerability(ctx context.Context, req *adminv1.PageVulnerabilityRequest) (*adminv1.PageVulnerabilityResponse, error) {
	return s.biz.PageVulnerability(ctx, req)
}

// PageDeliveryDrift 分页查询 Helm/GitOps 期望状态与观测状态的漂移时间线。
func (s *ClusterInsightService) PageDeliveryDrift(ctx context.Context, req *adminv1.PageDeliveryDriftRequest) (*adminv1.PageDeliveryDriftResponse, error) {
	return s.biz.PageDeliveryDrift(ctx, req)
}
