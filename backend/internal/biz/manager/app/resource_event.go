package app

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
)

// ResourceEventCase 提供resource_event的授权查询业务。
type ResourceEventCase struct {
	*biz.BaseCase
	clusterInfoRepo   *gendata.ClusterInfoRepository
	resourceEventRepo *gendata.ResourceEventRepository
	resource          *ResourceInfoCase
}

// NewResourceEventCase 创建resource_event查询业务。
func NewResourceEventCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	resourceEventRepo *gendata.ResourceEventRepository,
	resource *ResourceInfoCase,
) *ResourceEventCase {
	return &ResourceEventCase{
		BaseCase:          baseCase,
		clusterInfoRepo:   clusterInfoRepo,
		resourceEventRepo: resourceEventRepo,
		resource:          resource,
	}
}

// ListEvent 查询授权列表。
func (s *ResourceEventCase) ListEvent(ctx context.Context, req *appv1.ListEventRequest) (*appv1.ListEventResponse, error) {
	rows, total, err := listObservation[appv1.EventOverview](ctx, s.BaseCase, new(s.resourceEventRepo.Query(ctx).ResourceEvent.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, "resource_event", observationFilter{ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, PageNum: req.PageNum, PageSize: req.PageSize, ResourceUid: req.ResourceUid, View: "events"})
	if err != nil {
		return nil, err
	}
	return &appv1.ListEventResponse{Events: rows, Total: total}, nil
}

// GetEvent 查询授权详情。
func (s *ResourceEventCase) GetEvent(ctx context.Context, req *appv1.GetEventRequest) (*appv1.GetEventResponse, error) {
	row, err := getObservation[appv1.EventOverview](ctx, s.BaseCase, new(s.resourceEventRepo.Query(ctx).ResourceEvent.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, "resource_event", "events", req.Id)
	if err != nil {
		return nil, err
	}
	return &appv1.GetEventResponse{Event: row}, nil
}

const eventProjection = "r.id, r.cluster_id, c.name AS cluster_name, r.namespace, r.kind, r.name, r.reason, CAST(r.last_occurred_at AS CHAR) AS observed_at, r.resource_uid, r.message, r.event_type AS status, r.event_count"
