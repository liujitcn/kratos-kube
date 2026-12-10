package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// ClusterStatusService 提供cluster_status管理服务。
type ClusterStatusService struct {
	adminv1.UnimplementedClusterStatusServiceServer
	biz *admin.ClusterStatusCase
}

// NewClusterStatusService 创建业务服务。
func NewClusterStatusService(biz *admin.ClusterStatusCase) *ClusterStatusService {
	return &ClusterStatusService{biz: biz}
}

// PageClusterStatus 分页查询授权记录。
func (s *ClusterStatusService) PageClusterStatus(ctx context.Context, req *adminv1.PageClusterStatusRequest) (*adminv1.PageClusterStatusResponse, error) {
	return s.biz.PageClusterStatus(ctx, req)
}

// GetClusterStatus 查询授权记录详情。
func (s *ClusterStatusService) GetClusterStatus(ctx context.Context, req *adminv1.GetClusterStatusRequest) (*adminv1.ClusterStatus, error) {
	return s.biz.GetClusterStatus(ctx, req)
}

// GetCapacityRecommendations 查询已授权集群的历史指标容量建议。
func (s *ClusterStatusService) GetCapacityRecommendations(ctx context.Context, req *adminv1.GetCapacityRecommendationsRequest) (*adminv1.GetCapacityRecommendationsResponse, error) {
	return s.biz.GetCapacityRecommendations(ctx, req)
}
