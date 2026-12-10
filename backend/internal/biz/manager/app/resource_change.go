package app

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
)

// ResourceChangeCase 提供resource_change的授权查询业务。
type ResourceChangeCase struct {
	*biz.BaseCase
	clusterInfoRepo    *gendata.ClusterInfoRepository
	resourceChangeRepo *gendata.ResourceChangeRepository
	resource           *ResourceInfoCase
}

// NewResourceChangeCase 创建resource_change查询业务。
func NewResourceChangeCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	resourceChangeRepo *gendata.ResourceChangeRepository,
	resource *ResourceInfoCase,
) *ResourceChangeCase {
	return &ResourceChangeCase{
		BaseCase:           baseCase,
		clusterInfoRepo:    clusterInfoRepo,
		resourceChangeRepo: resourceChangeRepo,
		resource:           resource,
	}
}

// ListChange 查询授权列表。
func (s *ResourceChangeCase) ListChange(ctx context.Context, req *appv1.ListChangeRequest) (*appv1.ListChangeResponse, error) {
	rows, total, err := listObservation[appv1.ChangeOverview](ctx, s.BaseCase, new(s.resourceChangeRepo.Query(ctx).ResourceChange.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, "resource_change", observationFilter{ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, PageNum: req.PageNum, PageSize: req.PageSize, ResourceUid: req.ResourceUid, View: "timeline"})
	if err != nil {
		return nil, err
	}
	return &appv1.ListChangeResponse{Changes: rows, Total: total}, nil
}

// GetChange 查询授权详情。
func (s *ResourceChangeCase) GetChange(ctx context.Context, req *appv1.GetChangeRequest) (*appv1.GetChangeResponse, error) {
	row, err := getObservation[appv1.ChangeOverview](ctx, s.BaseCase, new(s.resourceChangeRepo.Query(ctx).ResourceChange.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, "resource_change", "timeline", req.Id)
	if err != nil {
		return nil, err
	}
	return &appv1.GetChangeResponse{Change: row}, nil
}

const changeProjection = "r.id, r.cluster_id, c.name AS cluster_name, r.namespace, r.kind, r.name, r.health_status, r.reason, CAST(r.observed_at AS CHAR) AS observed_at, r.resource_uid, r.change_type AS status, CAST(r.changed_fields AS CHAR) AS changed_fields"
