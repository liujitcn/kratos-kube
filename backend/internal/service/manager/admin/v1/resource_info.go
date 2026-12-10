package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// ResourceInfoService 提供resource_info管理服务。
type ResourceInfoService struct {
	adminv1.UnimplementedResourceInfoServiceServer
	biz *admin.ResourceInfoCase
}

// NewResourceInfoService 创建业务服务。
func NewResourceInfoService(biz *admin.ResourceInfoCase) *ResourceInfoService {
	return &ResourceInfoService{biz: biz}
}

// OptionResourceNamespace 查询授权命名空间的选择项。
func (s *ResourceInfoService) OptionResourceNamespace(ctx context.Context, req *adminv1.OptionResourceNamespaceRequest) (*adminv1.OptionResourceNamespaceResponse, error) {
	return s.biz.OptionResourceNamespace(ctx, req)
}

// PageResourceInfo 分页查询授权记录。
func (s *ResourceInfoService) PageResourceInfo(ctx context.Context, req *adminv1.PageResourceInfoRequest) (*adminv1.PageResourceInfoResponse, error) {
	return s.biz.PageResourceInfo(ctx, req)
}

// GetResourceInfo 查询授权记录详情。
func (s *ResourceInfoService) GetResourceInfo(ctx context.Context, req *adminv1.GetResourceInfoRequest) (*adminv1.ResourceInfo, error) {
	return s.biz.GetResourceInfo(ctx, req)
}

// GetNamespaceStatistics 查询授权命名空间的资源统计。
func (s *ResourceInfoService) GetNamespaceStatistics(ctx context.Context, req *adminv1.GetNamespaceStatisticsRequest) (*adminv1.GetNamespaceStatisticsResponse, error) {
	return s.biz.GetNamespaceStatistics(ctx, req)
}

// ReadResourceManifest 查询授权资源的脱敏清单。
func (s *ResourceInfoService) ReadResourceManifest(ctx context.Context, req *adminv1.ReadResourceManifestRequest) (*adminv1.ReadResourceManifestResponse, error) {
	return s.biz.ReadResourceManifest(ctx, req)
}

// CompareResources 比较授权的同类型资源。
func (s *ResourceInfoService) CompareResources(ctx context.Context, req *adminv1.CompareResourcesRequest) (*adminv1.CompareResourcesResponse, error) {
	return s.biz.CompareResources(ctx, req)
}

// ReadPodLog 读取授权活动 Pod 日志。
func (s *ResourceInfoService) ReadPodLog(ctx context.Context, req *adminv1.ReadPodLogRequest) (*adminv1.ReadPodLogResponse, error) {
	return s.biz.ReadPodLog(ctx, req)
}
