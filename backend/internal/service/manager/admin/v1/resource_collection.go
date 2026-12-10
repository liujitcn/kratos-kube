package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// ResourceCollectionService 提供resource_collection管理服务。
type ResourceCollectionService struct {
	adminv1.UnimplementedResourceCollectionServiceServer
	biz *admin.ResourceCollectionCase
}

// NewResourceCollectionService 创建业务服务。
func NewResourceCollectionService(biz *admin.ResourceCollectionCase) *ResourceCollectionService {
	return &ResourceCollectionService{biz: biz}
}

// PageResourceCollection 分页查询授权记录。
func (s *ResourceCollectionService) PageResourceCollection(ctx context.Context, req *adminv1.PageResourceCollectionRequest) (*adminv1.PageResourceCollectionResponse, error) {
	return s.biz.PageResourceCollection(ctx, req)
}

// GetResourceCollection 查询授权记录详情。
func (s *ResourceCollectionService) GetResourceCollection(ctx context.Context, req *adminv1.GetResourceCollectionRequest) (*adminv1.ResourceCollection, error) {
	return s.biz.GetResourceCollection(ctx, req)
}
