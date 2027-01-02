package admin

import (
	"context"
	"strconv"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/projectscope"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"gorm.io/gen"
	"gorm.io/gen/field"
)

const clusterInsightPageSize = 100

// ClusterInsightCase 提供 集群洞察 可选数据源洞察查询。
type ClusterInsightCase struct {
	*biz.BaseCase
	clusterInfoRepo        *data.ClusterInfoRepository
	trafficEdgeRepo        *data.TrafficEdgeSnapshotRepository
	vulnerabilityRepo      *data.VulnerabilityRepository
	deliveryDriftRepo      *data.DeliveryDriftRepository
	resourceCollectionRepo *data.ResourceCollectionRepository
}

type insightScope struct {
	TenantID  int64
	ProjectID int64
	ClusterID int64
}

type insightCoverage struct {
	Complete     bool
	RbacWithheld bool
	Truncated    bool
	Stale        bool
	LimitedBy    string
}

// NewClusterInsightCase 创建 集群洞察 可选数据源洞察查询用例。
func NewClusterInsightCase(baseCase *biz.BaseCase, clusterInfoRepo *data.ClusterInfoRepository, trafficEdgeRepo *data.TrafficEdgeSnapshotRepository, vulnerabilityRepo *data.VulnerabilityRepository, deliveryDriftRepo *data.DeliveryDriftRepository, resourceCollectionRepo *data.ResourceCollectionRepository) *ClusterInsightCase {
	return &ClusterInsightCase{BaseCase: baseCase, clusterInfoRepo: clusterInfoRepo, trafficEdgeRepo: trafficEdgeRepo, vulnerabilityRepo: vulnerabilityRepo, deliveryDriftRepo: deliveryDriftRepo, resourceCollectionRepo: resourceCollectionRepo}
}

// PageTrafficEdge 分页查询时间窗口内的服务流量边。
func (s *ClusterInsightCase) PageTrafficEdge(ctx context.Context, req *adminv1.PageTrafficEdgeRequest) (*adminv1.PageTrafficEdgeResponse, error) {
	var from, to time.Time
	var err error
	from, to, err = parseInsightTimeRange(req.GetFromTime(), req.GetToTime())
	if err != nil {
		return nil, err
	}
	var scope insightScope
	scope, err = s.clusterScope(ctx, req.GetClusterId())
	if err != nil {
		return nil, err
	}
	if s.trafficEdgeRepo == nil || s.resourceCollectionRepo == nil {
		return &adminv1.PageTrafficEdgeResponse{Coverage: unavailableInsightCoverage()}, nil
	}
	query := s.trafficEdgeRepo.Query(ctx).TrafficEdgeSnapshot.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=?", scope.TenantID, scope.ProjectID, scope.ClusterID))
	if req.GetNamespace() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("(from_namespace=? OR to_namespace=?)", req.GetNamespace(), req.GetNamespace()))
	}
	if req.GetResourceUid() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("(from_uid=? OR to_uid=?)", req.GetResourceUid(), req.GetResourceUid()))
	}
	if req.GetSource() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("source=?", req.GetSource()))
	}
	if !from.IsZero() {
		query = query.Where(field.NewUnsafeFieldRaw("window_end>=?", from))
	}
	if !to.IsZero() {
		query = query.Where(field.NewUnsafeFieldRaw("window_start<=?", to))
	}
	var total int64
	total, err = query.Count()
	if err != nil {
		return nil, err
	}
	pageSize := insightPageSize(req.GetPageSize())
	rows, err := query.Order(field.NewUnsafeFieldRaw("window_end DESC, id DESC")).Offset((max(int(req.GetPageNum()), 1) - 1) * pageSize).Limit(pageSize).Find()
	if err != nil {
		return nil, err
	}
	coverage, err := s.insightCoverageForRows(ctx, scope.TenantID, scope.ClusterID, total, len(rows), func(coverage *insightCoverage) {
		for _, row := range rows {
			coverage.Complete = coverage.Complete && row.CoverageComplete
			coverage.RbacWithheld = coverage.RbacWithheld || row.RBACWithheld
			coverage.Stale = coverage.Stale || row.Freshness == "stale" || row.Status == "stale" || row.Status == "partial" || row.Status == "unknown"
		}
	})
	if err != nil {
		return nil, err
	}
	response := &adminv1.PageTrafficEdgeResponse{Total: total, Coverage: s.insightCoverage(coverage)}
	for _, row := range rows {
		response.Items = append(response.Items, trafficEdge(row))
	}
	return response, nil
}

// PageVulnerability 分页查询镜像和工作负载漏洞结果。
func (s *ClusterInsightCase) PageVulnerability(ctx context.Context, req *adminv1.PageVulnerabilityRequest) (*adminv1.PageVulnerabilityResponse, error) {
	var err error
	var scope insightScope
	scope, err = s.clusterScope(ctx, req.GetClusterId())
	if err != nil {
		return nil, err
	}
	if s.vulnerabilityRepo == nil || s.resourceCollectionRepo == nil {
		return &adminv1.PageVulnerabilityResponse{Coverage: unavailableInsightCoverage()}, nil
	}
	query := s.vulnerabilityRepo.Query(ctx).Vulnerability.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=?", scope.TenantID, scope.ProjectID, scope.ClusterID))
	if req.GetNamespace() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("namespace=?", req.GetNamespace()))
	}
	if req.GetResourceUid() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("resource_uid=?", req.GetResourceUid()))
	}
	if req.GetImage() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("image LIKE ?", "%"+req.GetImage()+"%"))
	}
	if req.GetSeverity() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("severity=?", req.GetSeverity()))
	}
	if req.GetFreshness() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("freshness=?", req.GetFreshness()))
	}
	var total int64
	total, err = query.Count()
	if err != nil {
		return nil, err
	}
	pageSize := insightPageSize(req.GetPageSize())
	rows, err := query.Order(field.NewUnsafeFieldRaw("scanned_at DESC, id DESC")).Offset((max(int(req.GetPageNum()), 1) - 1) * pageSize).Limit(pageSize).Find()
	if err != nil {
		return nil, err
	}
	coverage, err := s.insightCoverageForRows(ctx, scope.TenantID, scope.ClusterID, total, len(rows), func(coverage *insightCoverage) {
		for _, row := range rows {
			coverage.Complete = coverage.Complete && row.CoverageComplete
			coverage.RbacWithheld = coverage.RbacWithheld || row.RBACWithheld
			coverage.Stale = coverage.Stale || row.Freshness == "stale" || row.Status == "partial" || row.Status == "unknown"
		}
	})
	if err != nil {
		return nil, err
	}
	response := &adminv1.PageVulnerabilityResponse{Total: total, Coverage: s.insightCoverage(coverage)}
	for _, row := range rows {
		response.Items = append(response.Items, vulnerability(row))
	}
	return response, nil
}

// PageDeliveryDrift 分页查询 Helm/GitOps 期望状态与观测状态的漂移时间线。
func (s *ClusterInsightCase) PageDeliveryDrift(ctx context.Context, req *adminv1.PageDeliveryDriftRequest) (*adminv1.PageDeliveryDriftResponse, error) {
	var from, to time.Time
	var err error
	from, to, err = parseInsightTimeRange(req.GetFromTime(), req.GetToTime())
	if err != nil {
		return nil, err
	}
	var scope insightScope
	scope, err = s.clusterScope(ctx, req.GetClusterId())
	if err != nil {
		return nil, err
	}
	if s.deliveryDriftRepo == nil || s.resourceCollectionRepo == nil {
		return &adminv1.PageDeliveryDriftResponse{Coverage: unavailableInsightCoverage()}, nil
	}
	query := s.deliveryDriftRepo.Query(ctx).DeliveryDrift.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=?", scope.TenantID, scope.ProjectID, scope.ClusterID))
	if req.GetNamespace() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("namespace=?", req.GetNamespace()))
	}
	if req.GetResourceUid() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("resource_uid=?", req.GetResourceUid()))
	}
	if req.GetSourceType() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("source_type=?", req.GetSourceType()))
	}
	if req.GetDriftStatus() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("drift_status=?", req.GetDriftStatus()))
	}
	if !from.IsZero() {
		query = query.Where(field.NewUnsafeFieldRaw("last_observed_at>=?", from))
	}
	if !to.IsZero() {
		query = query.Where(field.NewUnsafeFieldRaw("first_detected_at<=?", to))
	}
	var total int64
	total, err = query.Count()
	if err != nil {
		return nil, err
	}
	pageSize := insightPageSize(req.GetPageSize())
	rows, err := query.Order(field.NewUnsafeFieldRaw("last_observed_at DESC, id DESC")).Offset((max(int(req.GetPageNum()), 1) - 1) * pageSize).Limit(pageSize).Find()
	if err != nil {
		return nil, err
	}
	coverage, err := s.insightCoverageForRows(ctx, scope.TenantID, scope.ClusterID, total, len(rows), func(coverage *insightCoverage) {
		for _, row := range rows {
			coverage.Complete = coverage.Complete && row.CoverageComplete
			coverage.RbacWithheld = coverage.RbacWithheld || row.RBACWithheld
			coverage.Stale = coverage.Stale || row.Freshness == "stale" || row.DriftStatus == "unknown" || row.DriftStatus == "partial"
		}
	})
	if err != nil {
		return nil, err
	}
	response := &adminv1.PageDeliveryDriftResponse{Total: total, Coverage: s.insightCoverage(coverage)}
	for _, row := range rows {
		response.Items = append(response.Items, deliveryDrift(row))
	}
	return response, nil
}

// clusterScope 查询当前用户可访问且处于启用状态的集群范围。
func (s *ClusterInsightCase) clusterScope(ctx context.Context, clusterIDText string) (insightScope, error) {
	clusterID, err := strconv.ParseInt(clusterIDText, 10, 64)
	if err != nil || clusterID <= 0 {
		return insightScope{}, errorsx.InvalidArgument("集群ID必须为有效正整数")
	}
	var query gen.Dao
	query, err = projectscope.Query(ctx, s.BaseCase, s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).Unscoped().As("c").Where(field.NewUnsafeFieldRaw("c.id=? AND c.status=1 AND c.deleted_at=0", clusterID)), "c")
	if err != nil {
		return insightScope{}, err
	}
	var scope insightScope
	err = query.Select(field.NewUnsafeFieldRaw("c.tenant_id,c.project_id,c.id AS cluster_id")).Scan(&scope)
	if err != nil {
		return insightScope{}, err
	}
	if scope.ClusterID == 0 {
		return insightScope{}, errorsx.ResourceNotFound("集群不存在或无访问权限")
	}
	return scope, nil
}

// parseInsightTimeRange 解析可选的 RFC3339 时间窗口。
func parseInsightTimeRange(fromText, toText string) (time.Time, time.Time, error) {
	var from, to time.Time
	var err error
	if fromText != "" {
		from, err = time.Parse(time.RFC3339, fromText)
		if err != nil {
			return time.Time{}, time.Time{}, errorsx.InvalidArgument("开始时间必须为有效 RFC3339 时间")
		}
	}
	if toText != "" {
		to, err = time.Parse(time.RFC3339, toText)
		if err != nil {
			return time.Time{}, time.Time{}, errorsx.InvalidArgument("结束时间必须为有效 RFC3339 时间")
		}
	}
	if !from.IsZero() && !to.IsZero() && from.After(to) {
		return time.Time{}, time.Time{}, errorsx.InvalidArgument("开始时间不能晚于结束时间")
	}
	return from, to, nil
}

// insightCoverageForRows 汇总行级覆盖状态并补充集群权限受限状态。
func (s *ClusterInsightCase) insightCoverageForRows(ctx context.Context, tenantID, clusterID, total int64, returned int, enrich func(*insightCoverage)) (insightCoverage, error) {
	coverage := insightCoverage{Complete: total > 0}
	if total == 0 {
		coverage.LimitedBy = "no_data"
	}
	if int64(returned) < total {
		coverage.Truncated = true
		coverage.LimitedBy = "page_size"
	}
	enrich(&coverage)
	withheldCount, err := s.resourceCollectionRepo.Query(ctx).ResourceCollection.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=? AND status=4", tenantID, clusterID)).Count()
	if err != nil {
		return insightCoverage{}, err
	}
	if withheldCount > 0 {
		coverage.Complete = false
		coverage.RbacWithheld = true
		coverage.LimitedBy = "permission_denied"
	}
	if !coverage.Complete && coverage.LimitedBy == "" {
		coverage.LimitedBy = "source_coverage"
	}
	if coverage.Stale && coverage.LimitedBy == "" {
		coverage.LimitedBy = "stale_source"
	}
	return coverage, nil
}

// insightCoverage 将洞察覆盖状态转换为管理端协议。
func (s *ClusterInsightCase) insightCoverage(coverage insightCoverage) *adminv1.InsightCoverage {
	return &adminv1.InsightCoverage{Complete: coverage.Complete, RbacWithheld: coverage.RbacWithheld, Truncated: coverage.Truncated, Stale: coverage.Stale, LimitedBy: coverage.LimitedBy, GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano)}
}

// unavailableInsightCoverage 返回数据仓储不可用时的明确降级状态。
func unavailableInsightCoverage() *adminv1.InsightCoverage {
	return &adminv1.InsightCoverage{LimitedBy: "insight_store_unavailable", GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano)}
}

// insightPageSize 统一限制洞察查询的分页大小。
func insightPageSize(pageSize int32) int {
	return min(max(int(pageSize), 1), clusterInsightPageSize)
}

// trafficEdge 将数据层流量边转换为协议对象。
func trafficEdge(row *models.TrafficEdgeSnapshot) *adminv1.TrafficEdgeSnapshot {
	return &adminv1.TrafficEdgeSnapshot{Id: strconv.FormatInt(row.ID, 10), TenantId: strconv.FormatInt(row.TenantID, 10), ProjectId: strconv.FormatInt(row.ProjectID, 10), ClusterId: strconv.FormatInt(row.ClusterID, 10), Source: row.Source, SourceRef: row.SourceRef, FromUid: row.FromUID, FromKind: row.FromKind, FromNamespace: row.FromNamespace, FromName: row.FromName, ToUid: row.ToUID, ToKind: row.ToKind, ToNamespace: row.ToNamespace, ToName: row.ToName, WindowStart: row.WindowStart.UTC().Format(time.RFC3339Nano), WindowEnd: row.WindowEnd.UTC().Format(time.RFC3339Nano), RequestCount: row.RequestCount, ErrorCount: row.ErrorCount, ErrorRate: row.ErrorRate, LatencyP50Ms: row.LatencyP50Ms, LatencyP95Ms: row.LatencyP95Ms, LatencyP99Ms: row.LatencyP99Ms, Freshness: row.Freshness, Status: row.Status, CoverageComplete: row.CoverageComplete, RbacWithheld: row.RBACWithheld, ObservedAt: row.ObservedAt.UTC().Format(time.RFC3339Nano), Summary: row.Summary}
}

// vulnerability 将数据层漏洞结果转换为协议对象。
func vulnerability(row *models.Vulnerability) *adminv1.Vulnerability {
	return &adminv1.Vulnerability{Id: strconv.FormatInt(row.ID, 10), TenantId: strconv.FormatInt(row.TenantID, 10), ProjectId: strconv.FormatInt(row.ProjectID, 10), ClusterId: strconv.FormatInt(row.ClusterID, 10), ResourceUid: row.ResourceUID, ApiGroup: row.APIGroup, Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, Image: row.Image, VulnerabilityId: row.VulnerabilityID, Severity: row.Severity, PackageName: row.PackageName, InstalledVersion: row.InstalledVersion, FixedVersion: row.FixedVersion, Scanner: row.Scanner, ScannerVersion: row.ScannerVersion, ScannedAt: row.ScannedAt.UTC().Format(time.RFC3339Nano), Freshness: row.Freshness, Status: row.Status, CoverageComplete: row.CoverageComplete, RbacWithheld: row.RBACWithheld, Summary: row.Summary}
}

// deliveryDrift 将数据层交付漂移转换为协议对象。
func deliveryDrift(row *models.DeliveryDrift) *adminv1.DeliveryDrift {
	result := &adminv1.DeliveryDrift{Id: strconv.FormatInt(row.ID, 10), TenantId: strconv.FormatInt(row.TenantID, 10), ProjectId: strconv.FormatInt(row.ProjectID, 10), ClusterId: strconv.FormatInt(row.ClusterID, 10), ResourceUid: row.ResourceUID, ApiGroup: row.APIGroup, Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, SourceType: row.SourceType, SourceRef: row.SourceRef, SourceRevision: row.SourceRevision, ExpectedVersion: row.ExpectedVersion, ObservedVersion: row.ObservedVersion, DriftStatus: row.DriftStatus, FirstDetectedAt: row.FirstDetectedAt.UTC().Format(time.RFC3339Nano), LastObservedAt: row.LastObservedAt.UTC().Format(time.RFC3339Nano), Freshness: row.Freshness, CoverageComplete: row.CoverageComplete, RbacWithheld: row.RBACWithheld, EvidenceRef: row.EvidenceRef, Summary: row.Summary}
	if row.ResolvedAt != nil {
		result.ResolvedAt = row.ResolvedAt.UTC().Format(time.RFC3339Nano)
	}
	return result
}
