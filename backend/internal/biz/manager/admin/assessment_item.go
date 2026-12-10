package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
)

// AssessmentItemCase 提供assessment_item业务查询。
type AssessmentItemCase struct {
	*biz.BaseCase
	assessmentItemRepo *gendata.AssessmentItemRepository
	clusterInfoRepo    *gendata.ClusterInfoRepository
}

// NewAssessmentItemCase 创建业务查询。
func NewAssessmentItemCase(
	baseCase *biz.BaseCase,
	assessmentItemRepo *gendata.AssessmentItemRepository,
	clusterInfoRepo *gendata.ClusterInfoRepository,
) *AssessmentItemCase {
	return &AssessmentItemCase{
		BaseCase:           baseCase,
		assessmentItemRepo: assessmentItemRepo,
		clusterInfoRepo:    clusterInfoRepo,
	}
}

// PageAssessmentItem 分页查询授权记录。
func (s *AssessmentItemCase) PageAssessmentItem(ctx context.Context, req *adminv1.PageAssessmentItemRequest) (*adminv1.PageAssessmentItemResponse, error) {
	rows, total, err := pageRows[adminv1.AssessmentItem](ctx, s.BaseCase, new(s.assessmentItemRepo.Query(ctx).AssessmentItem.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, assessmentitemRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, Category: req.Category, AssessmentId: req.AssessmentId, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageAssessmentItemResponse{AssessmentItems: rows, Total: total}, nil
}

// GetAssessmentItem 查询指定授权记录。
func (s *AssessmentItemCase) GetAssessmentItem(ctx context.Context, req *adminv1.GetAssessmentItemRequest) (*adminv1.AssessmentItem, error) {
	return getRow[adminv1.AssessmentItem](ctx, s.BaseCase, new(s.assessmentItemRepo.Query(ctx).AssessmentItem.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, assessmentitemRead, req.GetId())
}

var assessmentitemRead = readSpec{
	table:          models.TableNameAssessmentItem,
	project:        false,
	softDelete:     false,
	includeRetired: true,
	filters:        []string{"tenant_id", "cluster_id", "kind", "namespace", "category", "assessment_id"},
	search:         []string{"name", "kind", "api_group", "check_code"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  COALESCE(CAST(r.assessment_id AS CHAR),'') AS assessment_id,
  COALESCE(CAST(r.resource_id AS CHAR),'') AS resource_id,
  r.resource_uid,
  r.api_group,
  r.kind,
  r.namespace,
  r.name,
  r.check_code,
  r.category,
  r.severity,
  r.result,
  r.message,
  COALESCE(CAST(r.evidence AS CHAR),'') AS evidence,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at`,
}
