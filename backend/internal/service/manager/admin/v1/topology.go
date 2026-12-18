package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// TopologyService 提供资源结构拓扑查询服务。
type TopologyService struct {
	adminv1.UnimplementedTopologyServiceServer
	biz *admin.TopologyCase
}

// NewTopologyService 创建资源结构拓扑查询服务。
func NewTopologyService(biz *admin.TopologyCase) *TopologyService {
	return &TopologyService{biz: biz}
}

// GetTopology 查询授权集群的资源结构拓扑。
func (s *TopologyService) GetTopology(ctx context.Context, req *adminv1.GetTopologyRequest) (*adminv1.GetTopologyResponse, error) {
	return s.biz.GetTopology(ctx, req)
}
