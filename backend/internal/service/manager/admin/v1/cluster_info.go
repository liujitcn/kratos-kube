package v1

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// ClusterInfoService 提供cluster_info管理服务。
type ClusterInfoService struct {
	adminv1.UnimplementedClusterInfoServiceServer
	biz *admin.ClusterInfoCase
}

// NewClusterInfoService 创建业务服务。
func NewClusterInfoService(biz *admin.ClusterInfoCase) *ClusterInfoService {
	return &ClusterInfoService{biz: biz}
}

// OptionClusterInfo 查询已授权集群的选择项。
func (s *ClusterInfoService) OptionClusterInfo(ctx context.Context, _ *adminv1.OptionClusterInfoRequest) (*adminv1.OptionClusterInfoResponse, error) {
	return s.biz.OptionClusterInfo(ctx)
}

// PageClusterInfo 分页查询授权记录。
func (s *ClusterInfoService) PageClusterInfo(ctx context.Context, req *adminv1.PageClusterInfoRequest) (*adminv1.PageClusterInfoResponse, error) {
	return s.biz.PageClusterInfo(ctx, req)
}

// ListClusterOverview 查询已授权集群的监控总览。
func (s *ClusterInfoService) ListClusterOverview(ctx context.Context, req *adminv1.ListClusterOverviewRequest) (*adminv1.ListClusterOverviewResponse, error) {
	return s.biz.ListClusterOverview(ctx, req)
}

// GetClusterInfo 查询授权记录详情。
func (s *ClusterInfoService) GetClusterInfo(ctx context.Context, req *adminv1.GetClusterInfoRequest) (*adminv1.ClusterInfo, error) {
	return s.biz.GetClusterInfo(ctx, req)
}

// SaveClusterInfo 新增或更新业务配置。
func (s *ClusterInfoService) SaveClusterInfo(ctx context.Context, req *adminv1.SaveClusterInfoRequest) (*adminv1.ClusterInfo, error) {
	return s.biz.SaveClusterInfo(ctx, req)
}

// DeleteClusterInfo 删除业务配置。
func (s *ClusterInfoService) DeleteClusterInfo(ctx context.Context, req *adminv1.DeleteClusterInfoRequest) (*emptypb.Empty, error) {
	return s.biz.DeleteClusterInfo(ctx, req)
}

// TestClusterConnection 验证集群连接状态及实际身份。
func (s *ClusterInfoService) TestClusterConnection(ctx context.Context, req *adminv1.TestClusterConnectionRequest) (*adminv1.TestClusterConnectionResponse, error) {
	return s.biz.TestClusterConnection(ctx, req)
}
