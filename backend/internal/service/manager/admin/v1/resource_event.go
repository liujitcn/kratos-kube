package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// ResourceEventService 提供resource_event管理服务。
type ResourceEventService struct {
	adminv1.UnimplementedResourceEventServiceServer
	biz *admin.ResourceEventCase
}

// NewResourceEventService 创建业务服务。
func NewResourceEventService(biz *admin.ResourceEventCase) *ResourceEventService {
	return &ResourceEventService{biz: biz}
}

// PageResourceEvent 分页查询授权记录。
func (s *ResourceEventService) PageResourceEvent(ctx context.Context, req *adminv1.PageResourceEventRequest) (*adminv1.PageResourceEventResponse, error) {
	return s.biz.PageResourceEvent(ctx, req)
}

// GetResourceEvent 查询授权记录详情。
func (s *ResourceEventService) GetResourceEvent(ctx context.Context, req *adminv1.GetResourceEventRequest) (*adminv1.ResourceEvent, error) {
	return s.biz.GetResourceEvent(ctx, req)
}
