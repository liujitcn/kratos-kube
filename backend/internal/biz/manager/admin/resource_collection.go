package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
)

// ResourceCollectionCase 提供resource_collection业务查询。
type ResourceCollectionCase struct {
	*biz.BaseCase
	clusterInfoRepo        *gendata.ClusterInfoRepository
	resourceCollectionRepo *gendata.ResourceCollectionRepository
}

// NewResourceCollectionCase 创建业务查询。
func NewResourceCollectionCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	resourceCollectionRepo *gendata.ResourceCollectionRepository,
) *ResourceCollectionCase {
	return &ResourceCollectionCase{
		BaseCase:               baseCase,
		clusterInfoRepo:        clusterInfoRepo,
		resourceCollectionRepo: resourceCollectionRepo,
	}
}

// PageResourceCollection 分页查询授权记录。
func (s *ResourceCollectionCase) PageResourceCollection(ctx context.Context, req *adminv1.PageResourceCollectionRequest) (*adminv1.PageResourceCollectionResponse, error) {
	rows, total, err := pageRows[adminv1.ResourceCollection](ctx, s.BaseCase, new(s.resourceCollectionRepo.Query(ctx).ResourceCollection.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourcecollectionRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, Status: req.Status, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageResourceCollectionResponse{ResourceCollections: rows, Total: total}, nil
}

// GetResourceCollection 查询指定授权记录。
func (s *ResourceCollectionCase) GetResourceCollection(ctx context.Context, req *adminv1.GetResourceCollectionRequest) (*adminv1.ResourceCollection, error) {
	return getRow[adminv1.ResourceCollection](ctx, s.BaseCase, new(s.resourceCollectionRepo.Query(ctx).ResourceCollection.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourcecollectionRead, req.GetId())
}

var resourcecollectionRead = readSpec{
	table:      models.TableNameResourceCollection,
	project:    false,
	softDelete: false,
	filters:    []string{"tenant_id", "cluster_id", "kind", "namespace", "status"},
	search:     []string{"kind", "api_group"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  r.api_group,
  r.api_version,
  r.api_resource,
  r.kind,
  r.scope_type,
  r.namespace,
  r.status,
  r.resource_version,
  COALESCE(CAST(r.last_synced_at AS CHAR),'') AS last_synced_at,
  COALESCE(CAST(r.last_event_at AS CHAR),'') AS last_event_at,
  r.error_message,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at`,
}
