package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
)

// ResourceEventCase 提供resource_event业务查询。
type ResourceEventCase struct {
	*biz.BaseCase
	clusterInfoRepo   *gendata.ClusterInfoRepository
	resourceEventRepo *gendata.ResourceEventRepository
}

// NewResourceEventCase 创建业务查询。
func NewResourceEventCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	resourceEventRepo *gendata.ResourceEventRepository,
) *ResourceEventCase {
	return &ResourceEventCase{
		BaseCase:          baseCase,
		clusterInfoRepo:   clusterInfoRepo,
		resourceEventRepo: resourceEventRepo,
	}
}

// PageResourceEvent 分页查询授权记录。
func (s *ResourceEventCase) PageResourceEvent(ctx context.Context, req *adminv1.PageResourceEventRequest) (*adminv1.PageResourceEventResponse, error) {
	rows, total, err := pageRows[adminv1.ResourceEvent](ctx, s.BaseCase, new(s.resourceEventRepo.Query(ctx).ResourceEvent.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourceeventRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, PageNum: req.PageNum, PageSize: req.PageSize, ResourceUid: req.ResourceUid, ApiGroup: req.ApiGroup, EventType: req.EventType})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageResourceEventResponse{ResourceEvents: rows, Total: total}, nil
}

// GetResourceEvent 查询指定授权记录。
func (s *ResourceEventCase) GetResourceEvent(ctx context.Context, req *adminv1.GetResourceEventRequest) (*adminv1.ResourceEvent, error) {
	return getRow[adminv1.ResourceEvent](ctx, s.BaseCase, new(s.resourceEventRepo.Query(ctx).ResourceEvent.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourceeventRead, req.GetId())
}

var resourceeventRead = readSpec{
	table:          models.TableNameResourceEvent,
	project:        false,
	softDelete:     false,
	includeRetired: true,
	filters:        []string{"tenant_id", "cluster_id", "kind", "namespace", "resource_uid", "event_type", "api_group"},
	search:         []string{"name", "reason", "kind", "api_group"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  r.event_uid,
  r.event_namespace,
  COALESCE(CAST(r.resource_id AS CHAR),'') AS resource_id,
  r.resource_uid,
  r.api_group,
  r.kind,
  r.namespace,
  r.name,
  r.event_type,
  r.reason,
  r.message,
  r.reporting_controller,
  r.reporting_instance,
  r.event_count,
  COALESCE(CAST(r.first_occurred_at AS CHAR),'') AS first_occurred_at,
  COALESCE(CAST(r.last_occurred_at AS CHAR),'') AS last_occurred_at,
  COALESCE(CAST(r.observed_at AS CHAR),'') AS observed_at,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at`,
}
