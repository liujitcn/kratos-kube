package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
	"google.golang.org/protobuf/types/known/emptypb"
)

// ClusterServiceService 提供应用管理服务。
type ClusterServiceService struct {
	adminv1.UnimplementedClusterServiceServiceServer
	biz      *admin.ClusterServiceCase
	delivery *admin.ClusterServiceDeliveryCase
}

// NewClusterServiceService 创建应用管理服务。
func NewClusterServiceService(biz *admin.ClusterServiceCase, delivery *admin.ClusterServiceDeliveryCase) *ClusterServiceService {
	return &ClusterServiceService{biz: biz, delivery: delivery}
}

// PageClusterService 分页查询应用。
func (s *ClusterServiceService) PageClusterService(ctx context.Context, req *adminv1.PageClusterServiceRequest) (*adminv1.PageClusterServiceResponse, error) {
	return s.biz.PageClusterService(ctx, req)
}

// GetClusterService 查询应用详情。
func (s *ClusterServiceService) GetClusterService(ctx context.Context, req *adminv1.GetClusterServiceRequest) (*adminv1.ClusterServiceDetail, error) {
	return s.biz.GetClusterService(ctx, req)
}

// RegisterDiscoveredClusterService 登记已发现应用。
func (s *ClusterServiceService) RegisterDiscoveredClusterService(ctx context.Context, req *adminv1.RegisterDiscoveredClusterServiceRequest) (*adminv1.ClusterServiceDetail, error) {
	return s.delivery.RegisterDiscoveredClusterService(ctx, req)
}

// SyncDiscoveredClusterService 同步外部交付来源版本。
func (s *ClusterServiceService) SyncDiscoveredClusterService(ctx context.Context, req *adminv1.GetClusterServiceRequest) (*adminv1.ClusterServiceDetail, error) {
	return s.delivery.SyncDiscoveredClusterService(ctx, req)
}

// SaveClusterService 保存应用。
func (s *ClusterServiceService) SaveClusterService(ctx context.Context, req *adminv1.SaveClusterServiceRequest) (*adminv1.ClusterService, error) {
	return s.biz.SaveClusterService(ctx, req)
}

// DeleteClusterService 删除应用。
func (s *ClusterServiceService) DeleteClusterService(ctx context.Context, req *adminv1.GetClusterServiceRequest) (*emptypb.Empty, error) {
	return s.biz.DeleteClusterService(ctx, req)
}

// PreviewClusterServiceManifest 预览多资源清单。
func (s *ClusterServiceService) PreviewClusterServiceManifest(ctx context.Context, req *adminv1.PreviewClusterServiceManifestRequest) (*adminv1.ClusterServiceResources, error) {
	return s.biz.PreviewClusterServiceManifest(ctx, req)
}

// SaveClusterServiceVersion 保存应用草稿版本。
func (s *ClusterServiceService) SaveClusterServiceVersion(ctx context.Context, req *adminv1.SaveClusterServiceVersionRequest) (*adminv1.ClusterServiceVersion, error) {
	return s.biz.SaveClusterServiceVersion(ctx, req)
}

// GetClusterServiceVersion 查询应用版本。
func (s *ClusterServiceService) GetClusterServiceVersion(ctx context.Context, req *adminv1.GetClusterServiceVersionRequest) (*adminv1.ClusterServiceVersionDetail, error) {
	return s.biz.GetClusterServiceVersion(ctx, req)
}

// PublishClusterServiceVersion 发布应用版本。
func (s *ClusterServiceService) PublishClusterServiceVersion(ctx context.Context, req *adminv1.GetClusterServiceVersionRequest) (*adminv1.ClusterServiceVersion, error) {
	return s.biz.PublishClusterServiceVersion(ctx, req)
}

// CompareClusterServiceVersion 对比应用版本。
func (s *ClusterServiceService) CompareClusterServiceVersion(ctx context.Context, req *adminv1.CompareClusterServiceVersionRequest) (*adminv1.CompareClusterServiceVersionResponse, error) {
	return s.biz.CompareClusterServiceVersion(ctx, req)
}

// PreviewClusterServiceRelease 预检应用发布。
func (s *ClusterServiceService) PreviewClusterServiceRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*adminv1.ClusterServiceReleaseResult, error) {
	return s.delivery.PreviewClusterServiceRelease(ctx, req)
}

// RunClusterServiceRelease 执行应用发布。
func (s *ClusterServiceService) RunClusterServiceRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*adminv1.ClusterServiceReleaseResult, error) {
	return s.delivery.RunClusterServiceRelease(ctx, req)
}

// ListClusterServiceReleases 查询应用发布记录。
func (s *ClusterServiceService) ListClusterServiceReleases(ctx context.Context, req *adminv1.ListClusterServiceReleasesRequest) (*adminv1.ListClusterServiceReleasesResponse, error) {
	return s.delivery.ListClusterServiceReleases(ctx, req)
}
