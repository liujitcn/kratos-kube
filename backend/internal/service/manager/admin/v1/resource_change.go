package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// ResourceChangeService 提供resource_change管理服务。
type ResourceChangeService struct {
	adminv1.UnimplementedResourceChangeServiceServer
	biz *admin.ResourceChangeCase
}

// NewResourceChangeService 创建业务服务。
func NewResourceChangeService(biz *admin.ResourceChangeCase) *ResourceChangeService {
	return &ResourceChangeService{biz: biz}
}

// PageResourceChange 分页查询授权记录。
func (s *ResourceChangeService) PageResourceChange(ctx context.Context, req *adminv1.PageResourceChangeRequest) (*adminv1.PageResourceChangeResponse, error) {
	return s.biz.PageResourceChange(ctx, req)
}

// GetResourceChange 查询授权记录详情。
func (s *ResourceChangeService) GetResourceChange(ctx context.Context, req *adminv1.GetResourceChangeRequest) (*adminv1.ResourceChange, error) {
	return s.biz.GetResourceChange(ctx, req)
}
