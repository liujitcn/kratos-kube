package v1

import (
	"context"

	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
)

// ResourceChangeService 提供resource_change业务接口。
type ResourceChangeService struct {
	appv1.UnimplementedResourceChangeServiceServer
	query *app.ResourceChangeCase
}

// NewResourceChangeService 创建业务服务。
func NewResourceChangeService(query *app.ResourceChangeCase) *ResourceChangeService {
	return &ResourceChangeService{query: query}
}

// ListChange 查询授权变更记录。
func (s *ResourceChangeService) ListChange(ctx context.Context, req *appv1.ListChangeRequest) (*appv1.ListChangeResponse, error) {
	return s.query.ListChange(ctx, req)
}

// GetChange 查询授权变更详情。
func (s *ResourceChangeService) GetChange(ctx context.Context, req *appv1.GetChangeRequest) (*appv1.GetChangeResponse, error) {
	return s.query.GetChange(ctx, req)
}
