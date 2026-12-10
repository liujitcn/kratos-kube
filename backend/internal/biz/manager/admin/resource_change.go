package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
)

// ResourceChangeCase 提供resource_change业务查询。
type ResourceChangeCase struct {
	*biz.BaseCase
	clusterInfoRepo    *gendata.ClusterInfoRepository
	resourceChangeRepo *gendata.ResourceChangeRepository
}

// NewResourceChangeCase 创建业务查询。
func NewResourceChangeCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	resourceChangeRepo *gendata.ResourceChangeRepository,
) *ResourceChangeCase {
	return &ResourceChangeCase{
		BaseCase:           baseCase,
		clusterInfoRepo:    clusterInfoRepo,
		resourceChangeRepo: resourceChangeRepo,
	}
}

// PageResourceChange 分页查询授权记录。
func (s *ResourceChangeCase) PageResourceChange(ctx context.Context, req *adminv1.PageResourceChangeRequest) (*adminv1.PageResourceChangeResponse, error) {
	rows, total, err := pageRows[adminv1.ResourceChange](ctx, s.BaseCase, new(s.resourceChangeRepo.Query(ctx).ResourceChange.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourcechangeRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, PageNum: req.PageNum, PageSize: req.PageSize, ResourceUid: req.ResourceUid, ApiGroup: req.ApiGroup})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageResourceChangeResponse{ResourceChanges: rows, Total: total}, nil
}

// GetResourceChange 查询指定授权记录。
func (s *ResourceChangeCase) GetResourceChange(ctx context.Context, req *adminv1.GetResourceChangeRequest) (*adminv1.ResourceChange, error) {
	return getRow[adminv1.ResourceChange](ctx, s.BaseCase, new(s.resourceChangeRepo.Query(ctx).ResourceChange.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourcechangeRead, req.GetId())
}

var resourcechangeRead = readSpec{
	table:          models.TableNameResourceChange,
	project:        false,
	softDelete:     false,
	includeRetired: true,
	filters:        []string{"tenant_id", "cluster_id", "kind", "namespace", "resource_uid", "api_group"},
	search:         []string{"name", "reason", "kind", "api_group"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  COALESCE(CAST(r.resource_id AS CHAR),'') AS resource_id,
  r.resource_uid,
  r.api_group,
  r.api_version,
  r.kind,
  r.namespace,
  r.name,
  r.change_type,
  r.change_category,
  r.resource_version,
  r.previous_resource_version,
  COALESCE(CAST(r.changed_fields AS CHAR),'') AS changed_fields,
  COALESCE(CAST(r.field_diffs AS CHAR),'') AS field_diffs,
  r.health_status,
  r.reason,
  COALESCE(CAST(r.observed_at AS CHAR),'') AS observed_at,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at`,
}
