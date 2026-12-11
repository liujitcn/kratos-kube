package v1

import (
	"context"

	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
)

// ResourceEventService 提供resource_event业务接口。
type ResourceEventService struct {
	appv1.UnimplementedResourceEventServiceServer
	query *app.ResourceEventCase
}

// NewResourceEventService 创建业务服务。
func NewResourceEventService(query *app.ResourceEventCase) *ResourceEventService {
	return &ResourceEventService{query: query}
}

// ListEvent 查询授权事件列表。
func (s *ResourceEventService) ListEvent(ctx context.Context, req *appv1.ListEventRequest) (*appv1.ListEventResponse, error) {
	return s.query.ListEvent(ctx, req)
}

// GetEvent 查询授权事件详情。
func (s *ResourceEventService) GetEvent(ctx context.Context, req *appv1.GetEventRequest) (*appv1.GetEventResponse, error) {
	return s.query.GetEvent(ctx, req)
}
