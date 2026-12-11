package v1

import (
	"context"

	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
)

// ClusterInfoService 提供cluster_info业务接口。
type ClusterInfoService struct {
	appv1.UnimplementedClusterInfoServiceServer
	query *app.ClusterInfoCase
}

// NewClusterInfoService 创建业务服务。
func NewClusterInfoService(query *app.ClusterInfoCase) *ClusterInfoService {
	return &ClusterInfoService{query: query}
}

// ListCluster 查询授权集群概况。
func (s *ClusterInfoService) ListCluster(ctx context.Context, req *appv1.ListClusterRequest) (*appv1.ListClusterResponse, error) {
	return s.query.ListCluster(ctx, req)
}
