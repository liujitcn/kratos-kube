package v1

import (
	"context"

	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
)

// ResourceInfoService 提供resource_info业务接口。
type ResourceInfoService struct {
	appv1.UnimplementedResourceInfoServiceServer
	query *app.ResourceInfoCase
}

// NewResourceInfoService 创建业务服务。
func NewResourceInfoService(query *app.ResourceInfoCase) *ResourceInfoService {
	return &ResourceInfoService{query: query}
}

// ListResource 查询授权资源列表。
func (s *ResourceInfoService) ListResource(ctx context.Context, req *appv1.ListResourceRequest) (*appv1.ListResourceResponse, error) {
	return s.query.ListResource(ctx, req)
}

// GetResource 查询授权资源详情。
func (s *ResourceInfoService) GetResource(ctx context.Context, req *appv1.GetResourceRequest) (*appv1.GetResourceResponse, error) {
	return s.query.GetResource(ctx, req)
}

// ReadPodLog 查询授权 Pod 日志快照。
func (s *ResourceInfoService) ReadPodLog(ctx context.Context, req *appv1.ReadPodLogRequest) (*appv1.ReadPodLogResponse, error) {
	return s.query.ReadPodLog(ctx, req)
}
