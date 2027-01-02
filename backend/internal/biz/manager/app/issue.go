package app

import (
	"context"
	"errors"
	"strconv"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/common/v1"
	projection "github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"gorm.io/gen"
	"gorm.io/gen/field"
	"gorm.io/gorm"
)

const defaultAppIssuePageSize = 20

// IssueCase 提供移动端最小化的 Issue 摘要查询。
type IssueCase struct {
	*biz.BaseCase
	clusterInfoRepo *data.ClusterInfoRepository
	issueInfoRepo   *data.IssueInfoRepository
}

// NewIssueCase 创建移动端 Issue 查询业务。
func NewIssueCase(baseCase *biz.BaseCase, clusterInfoRepo *data.ClusterInfoRepository, issueInfoRepo *data.IssueInfoRepository) *IssueCase {
	return &IssueCase{BaseCase: baseCase, clusterInfoRepo: clusterInfoRepo, issueInfoRepo: issueInfoRepo}
}

// ListIssue 分页查询当前用户可访问的活动 Issue 摘要。
func (s *IssueCase) ListIssue(ctx context.Context, req *appv1.ListIssueRequest) (*appv1.ListIssueResponse, error) {
	if s.issueInfoRepo == nil {
		return nil, errorsx.Internal("异常项投影服务暂不可用")
	}
	query, err := s.issueQuery(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetClusterId() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.cluster_id=?", req.GetClusterId()))
	}
	pageSize := int(req.GetPageSize())
	if pageSize <= 0 || pageSize > 100 {
		pageSize = defaultAppIssuePageSize
	}
	lifecycle := req.GetLifecycleStatus()
	if lifecycle == "" {
		lifecycle = "active"
	}
	query = query.Where(field.NewUnsafeFieldRaw("r.lifecycle_status=?", lifecycle))
	if req.GetNamespace() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.namespace=?", req.GetNamespace()))
	}
	if req.GetKind() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.kind=?", req.GetKind()))
	}
	if req.GetKeyword() != "" {
		keyword := "%" + req.GetKeyword() + "%"
		query = query.Where(field.NewUnsafeFieldRaw("(r.name LIKE ? OR r.kind LIKE ? OR r.code LIKE ? OR r.latest_summary LIKE ?)", keyword, keyword, keyword, keyword))
	}
	var total int64
	total, err = query.Count()
	if err != nil {
		return nil, err
	}
	var rows []issueRow
	err = query.Order(field.NewUnsafeFieldRaw("r.severity DESC, r.last_observed_at DESC, r.id ASC")).Offset((max(int(req.GetPageNum()), 1) - 1) * pageSize).Limit(pageSize).Scan(&rows)
	if err != nil {
		return nil, err
	}
	items := make([]*appv1.IssueOverview, 0, len(rows))
	for i := range rows {
		items = append(items, appIssueOverview(&rows[i]))
	}
	return &appv1.ListIssueResponse{Issues: items, Total: total}, nil
}

// GetIssue 查询当前用户可访问的 Issue 摘要。
func (s *IssueCase) GetIssue(ctx context.Context, req *appv1.GetIssueRequest) (*appv1.IssueOverview, error) {
	if s.issueInfoRepo == nil {
		return nil, errorsx.Internal("异常项投影服务暂不可用")
	}
	issueID, err := strconv.ParseInt(req.GetId(), 10, 64)
	if err != nil || issueID <= 0 {
		return nil, errorsx.InvalidArgument("异常项ID格式无效")
	}
	var query gen.Dao
	query, err = s.issueQuery(ctx)
	if err != nil {
		return nil, err
	}
	var row issueRow
	err = projection.TakeProjection(query.Where(field.NewUnsafeFieldRaw("r.id=?", issueID)), &row)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errorsx.ResourceNotFound("异常项不存在或无访问权限")
	}
	if err != nil {
		return nil, err
	}
	return appIssueOverview(&row), nil
}

type issueRow struct {
	models.IssueInfo
	ClusterName string
}

// issueQuery 只读取与授权集群的租户和项目同时相符的异常摘要。
func (s *IssueCase) issueQuery(ctx context.Context) (gen.Dao, error) {
	query := new(s.issueInfoRepo.Query(ctx).IssueInfo.WithContext(ctx).DO).Unscoped().As("r").
		Join(s.clusterInfoRepo.Query(ctx).ClusterInfo.As("c"), field.NewUnsafeFieldRaw("c.id=r.cluster_id AND c.tenant_id=r.tenant_id AND c.project_id=r.project_id")).
		Select(field.NewUnsafeFieldRaw("r.id,r.cluster_id,c.name AS cluster_name,r.namespace,r.kind,r.name,r.severity,r.lifecycle_status,r.latest_summary,r.last_observed_at"))
	return clusterQuery(ctx, s.BaseCase, query, false)
}

// appIssueOverview 将持久化异常项转换为移动端允许返回的摘要字段。
func appIssueOverview(issue *issueRow) *appv1.IssueOverview {
	return &appv1.IssueOverview{
		Id:              strconv.FormatInt(issue.ID, 10),
		ClusterId:       strconv.FormatInt(issue.ClusterID, 10),
		ClusterName:     issue.ClusterName,
		Namespace:       issue.Namespace,
		Kind:            issue.Kind,
		Name:            issue.Name,
		Severity:        commonv1.Severity(issue.Severity),
		LifecycleStatus: issue.LifecycleStatus,
		Summary:         issue.LatestSummary,
		ObservedAt:      issue.LastObservedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
	}
}
