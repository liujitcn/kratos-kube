package app

import (
	"context"
	"slices"
	"strconv"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/common/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"gorm.io/gen/field"
	"gorm.io/gorm"
)

const defaultAppIssuePageSize = 20

// IssueCase 提供移动端最小化的 Issue 摘要查询。
type IssueCase struct {
	*biz.BaseCase
	clusterInfoRepo *gendata.ClusterInfoRepository
	issueInfoRepo   *gendata.IssueInfoRepository
}

// NewIssueCase 创建移动端 Issue 查询业务。
func NewIssueCase(baseCase *biz.BaseCase, clusterInfoRepo *gendata.ClusterInfoRepository, issueInfoRepo *gendata.IssueInfoRepository) *IssueCase {
	return &IssueCase{BaseCase: baseCase, clusterInfoRepo: clusterInfoRepo, issueInfoRepo: issueInfoRepo}
}

// ListIssue 分页查询当前用户可访问的活动 Issue 摘要。
func (s *IssueCase) ListIssue(ctx context.Context, req *appv1.ListIssueRequest) (*appv1.ListIssueResponse, error) {
	if s.issueInfoRepo == nil {
		return nil, errorsx.Internal("异常项投影服务暂不可用")
	}
	clusterIDs, err := authorizedClusters(ctx, s.BaseCase, s.clusterInfoRepo, false)
	if err != nil {
		return nil, err
	}
	if req.GetClusterId() != "" {
		clusterID, parseErr := strconv.ParseInt(req.GetClusterId(), 10, 64)
		if parseErr != nil || !slices.Contains(clusterIDs, clusterID) {
			return &appv1.ListIssueResponse{Issues: []*appv1.IssueOverview{}, Total: 0}, nil
		}
		clusterIDs = []int64{clusterID}
	}
	pageSize := int(req.GetPageSize())
	if pageSize <= 0 || pageSize > 100 {
		pageSize = defaultAppIssuePageSize
	}
	lifecycle := req.GetLifecycleStatus()
	if lifecycle == "" {
		lifecycle = "active"
	}
	query := s.issueInfoRepo.Query(ctx).IssueInfo.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("cluster_id IN ?", clusterIDs))
	if lifecycle != "" {
		query = query.Where(field.NewUnsafeFieldRaw("lifecycle_status=?", lifecycle))
	}
	if req.GetNamespace() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("namespace=?", req.GetNamespace()))
	}
	if req.GetKind() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("kind=?", req.GetKind()))
	}
	if req.GetKeyword() != "" {
		keyword := "%" + req.GetKeyword() + "%"
		query = query.Where(field.NewUnsafeFieldRaw("(name LIKE ? OR kind LIKE ? OR code LIKE ? OR latest_summary LIKE ?)", keyword, keyword, keyword, keyword))
	}
	total, err := query.Count()
	if err != nil {
		return nil, err
	}
	rows, err := query.Order(field.NewUnsafeFieldRaw("severity DESC, last_observed_at DESC, id ASC")).Offset((max(int(req.GetPageNum()), 1) - 1) * pageSize).Limit(pageSize).Find()
	if err != nil {
		return nil, err
	}
	clusterNames, err := s.clusterNames(ctx, clusterIDs)
	if err != nil {
		return nil, err
	}
	items := make([]*appv1.IssueOverview, 0, len(rows))
	for _, row := range rows {
		items = append(items, appIssueOverview(*row, clusterNames[row.ClusterID]))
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
	clusterIDs, err := authorizedClusters(ctx, s.BaseCase, s.clusterInfoRepo, false)
	if err != nil {
		return nil, err
	}
	row, err := s.issueInfoRepo.Query(ctx).IssueInfo.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("id=? AND cluster_id IN ?", issueID, clusterIDs)).First()
	if err == gorm.ErrRecordNotFound {
		row = nil
		err = nil
	}
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errorsx.ResourceNotFound("异常项不存在或无访问权限")
	}
	clusterNames, err := s.clusterNames(ctx, []int64{row.ClusterID})
	if err != nil {
		return nil, err
	}
	return appIssueOverview(*row, clusterNames[row.ClusterID]), nil
}

// clusterNames 查询已授权集群名称，避免把管理端 Issue 的租户字段暴露给移动端。
func (s *IssueCase) clusterNames(ctx context.Context, clusterIDs []int64) (map[int64]string, error) {
	if len(clusterIDs) == 0 {
		return map[int64]string{}, nil
	}
	var rows []struct {
		ID   int64
		Name string
	}
	query := s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("id IN ?", clusterIDs))
	err := query.Select(field.NewUnsafeFieldRaw("id, name")).Scan(&rows)
	if err != nil {
		return nil, err
	}
	result := make(map[int64]string, len(rows))
	for _, row := range rows {
		result[row.ID] = row.Name
	}
	return result, nil
}

// appIssueOverview 将持久化异常项 转换为移动端允许返回的摘要字段。
func appIssueOverview(issue models.IssueInfo, clusterName string) *appv1.IssueOverview {
	return &appv1.IssueOverview{
		Id:              strconv.FormatInt(issue.ID, 10),
		ClusterId:       strconv.FormatInt(issue.ClusterID, 10),
		ClusterName:     clusterName,
		Namespace:       issue.Namespace,
		Kind:            issue.Kind,
		Name:            issue.Name,
		Severity:        commonv1.Severity(issue.Severity),
		LifecycleStatus: issue.LifecycleStatus,
		Summary:         issue.LatestSummary,
		ObservedAt:      issue.LastObservedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
	}
}
