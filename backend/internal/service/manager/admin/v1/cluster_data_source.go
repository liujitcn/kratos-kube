package v1

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// ClusterDataSourceService 提供cluster_data_source管理服务。
type ClusterDataSourceService struct {
	adminv1.UnimplementedClusterDataSourceServiceServer
	biz *admin.ClusterDataSourceCase
}

// NewClusterDataSourceService 创建业务服务。
func NewClusterDataSourceService(biz *admin.ClusterDataSourceCase) *ClusterDataSourceService {
	return &ClusterDataSourceService{biz: biz}
}

// PageClusterDataSource 分页查询授权记录。
func (s *ClusterDataSourceService) PageClusterDataSource(ctx context.Context, req *adminv1.PageClusterDataSourceRequest) (*adminv1.PageClusterDataSourceResponse, error) {
	return s.biz.PageClusterDataSource(ctx, req)
}

// QueryClusterCost 查询授权集群成本及数据源状态。
func (s *ClusterDataSourceService) QueryClusterCost(ctx context.Context, req *adminv1.QueryClusterCostRequest) (*adminv1.QueryClusterCostResponse, error) {
	return s.biz.QueryClusterCost(ctx, req)
}

// GetClusterDataSource 查询授权记录详情。
func (s *ClusterDataSourceService) GetClusterDataSource(ctx context.Context, req *adminv1.GetClusterDataSourceRequest) (*adminv1.ClusterDataSource, error) {
	return s.biz.GetClusterDataSource(ctx, req)
}

// SaveClusterDataSource 新增或更新业务配置。
func (s *ClusterDataSourceService) SaveClusterDataSource(ctx context.Context, req *adminv1.SaveClusterDataSourceRequest) (*adminv1.ClusterDataSource, error) {
	return s.biz.SaveClusterDataSource(ctx, req)
}

// DeleteClusterDataSource 删除业务配置。
func (s *ClusterDataSourceService) DeleteClusterDataSource(ctx context.Context, req *adminv1.DeleteClusterDataSourceRequest) (*emptypb.Empty, error) {
	return s.biz.DeleteClusterDataSource(ctx, req)
}
