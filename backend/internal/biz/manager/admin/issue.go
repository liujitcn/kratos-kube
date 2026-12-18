package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/gen"
	"gorm.io/gen/field"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	defaultIssuePageSize    = 20
	maxIssueCandidateCount  = 1000
	defaultContextMaxItems  = 50
	defaultContextMaxBytes  = 256 * 1024
	defaultContextWindow    = 24 * time.Hour
	maxContextItems         = 200
	maxContextBytes         = 1024 * 1024
	maxContextWindow        = 7 * 24 * time.Hour
	maxEvidenceSummaryBytes = 4096
)

const (
	issueHandlingOpen         = "open"
	issueHandlingAcknowledged = "acknowledged"
	issueHandlingSuppressed   = "suppressed"
)

// IssueCase 提供 集群洞察 当前 Issue 投影及有界证据上下文查询。
//
// 当前 Issue 由已有告警、资源健康投影和评估明细派生，避免在实时采集链路
// 尚未完成长期 ownership 改造前引入第二套事实源。每个来源仍保留稳定的
// source:id 标识，后续切换为持久化 issue_info 投影时可以保持 API 兼容。
type IssueCase struct {
	*biz.BaseCase
	clusterInfoRepo    *data.ClusterInfoRepository
	alertRecordRepo    *data.AlertRecordRepository
	resourceInfoRepo   *data.ResourceInfoRepository
	resourceEventRepo  *data.ResourceEventRepository
	resourceChangeRepo *data.ResourceChangeRepository
	assessmentItemRepo *data.AssessmentItemRepository
	issueInfoRepo      *data.IssueInfoRepository
	issueEvidenceRepo  *data.IssueEvidenceRepository
	issueAckRepo       *data.IssueAckRepository
	checkpointRepo     *data.CollectorCheckpointRepository
	tx                 data.Transaction
}

// NewIssueCase 创建 集群洞察 Issue 查询用例。
func NewIssueCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *data.ClusterInfoRepository,
	alertRecordRepo *data.AlertRecordRepository,
	resourceInfoRepo *data.ResourceInfoRepository,
	resourceEventRepo *data.ResourceEventRepository,
	resourceChangeRepo *data.ResourceChangeRepository,
	assessmentItemRepo *data.AssessmentItemRepository,
	issueInfoRepo *data.IssueInfoRepository,
	issueEvidenceRepo *data.IssueEvidenceRepository,
	issueAckRepo *data.IssueAckRepository,
	checkpointRepo *data.CollectorCheckpointRepository,
	tx data.Transaction,
) *IssueCase {
	return &IssueCase{
		BaseCase:           baseCase,
		clusterInfoRepo:    clusterInfoRepo,
		alertRecordRepo:    alertRecordRepo,
		resourceInfoRepo:   resourceInfoRepo,
		resourceEventRepo:  resourceEventRepo,
		resourceChangeRepo: resourceChangeRepo,
		assessmentItemRepo: assessmentItemRepo,
		issueInfoRepo:      issueInfoRepo,
		issueEvidenceRepo:  issueEvidenceRepo,
		issueAckRepo:       issueAckRepo,
		checkpointRepo:     checkpointRepo,
		tx:                 tx,
	}
}

// PageIssue 分页查询当前用户有权限访问的活动 Issue。
func (s *IssueCase) PageIssue(ctx context.Context, req *adminv1.PageIssueRequest) (*adminv1.PageIssueResponse, error) {
	filter := issueFilterFromRequest(req)
	if filter.lifecycleStatus == adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNSPECIFIED {
		filter.lifecycleStatus = adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE
	}
	page := max(int(req.GetPageNum()), 1)
	limit := int(req.GetPageSize())
	if limit <= 0 || limit > 100 {
		limit = defaultIssuePageSize
	}
	items, total, persistent, err := s.pagePersistentIssues(ctx, filter, page, limit)
	if err != nil {
		return nil, err
	}
	if persistent {
		return &adminv1.PageIssueResponse{Issues: items, Total: total}, nil
	}
	candidates, total, err := s.collectIssues(ctx, filter)
	if err != nil {
		return nil, err
	}
	start := min((page-1)*limit, len(candidates))
	end := min(start+limit, len(candidates))
	items = make([]*adminv1.Issue, 0, end-start)
	for _, candidate := range candidates[start:end] {
		items = append(items, candidate.issue)
	}
	return &adminv1.PageIssueResponse{Issues: items, Total: total}, nil
}

// GetIssue 查询指定 Issue，查询过程始终重新执行权限过滤。
func (s *IssueCase) GetIssue(ctx context.Context, req *adminv1.GetIssueRequest) (*adminv1.Issue, error) {
	source, sourceID, err := parseIssueID(req.GetId())
	if err != nil {
		return nil, err
	}
	if source == "issue" {
		issue, found, getErr := s.getPersistentIssue(ctx, sourceID)
		if getErr != nil {
			return nil, getErr
		}
		if found {
			return issue, nil
		}
		return nil, errorsx.ResourceNotFound("异常项不存在或无访问权限")
	}
	candidates, _, err := s.collectIssues(ctx, issueFilter{source: source, sourceID: sourceID})
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, errorsx.ResourceNotFound("异常项不存在或无访问权限")
	}
	return candidates[0].issue, nil
}

// GetIssueContext 查询指定 Issue 的有限证据集合，不返回未经权限过滤的原始对象。
func (s *IssueCase) GetIssueContext(ctx context.Context, req *adminv1.GetIssueContextRequest) (*adminv1.IssueContext, error) {
	issue, err := s.GetIssue(ctx, &adminv1.GetIssueRequest{Id: req.GetId()})
	if err != nil {
		return nil, err
	}
	maxItems := int(req.GetMaxItems())
	if maxItems <= 0 {
		maxItems = defaultContextMaxItems
	}
	maxItems = min(maxItems, maxContextItems)
	maxBytes := int(req.GetMaxBytes())
	if maxBytes <= 0 {
		maxBytes = defaultContextMaxBytes
	}
	maxBytes = min(maxBytes, maxContextBytes)
	window := time.Duration(req.GetTimeWindowSeconds()) * time.Second
	if window <= 0 {
		window = defaultContextWindow
	}
	window = min(window, maxContextWindow)
	from := time.Now().Add(-window)
	filter := contextFilter{clusterID: issue.GetClusterId(), resourceUID: issue.GetResourceUid(), kind: issue.GetKind(), from: from, maxItems: maxItems, maxBytes: maxBytes, resourceKinds: req.GetResourceKinds()}
	evidence := make([]*adminv1.IssueEvidence, 0, min(maxItems, 16))
	usedBytes := 0
	truncated := false
	rbacWithheld := issue.GetUnknownReason() == "permission_denied"
	appendEvidence := func(item *adminv1.IssueEvidence) {
		if len(evidence) >= maxItems {
			truncated = true
			return
		}
		size := evidenceSize(item)
		if usedBytes+size > maxBytes {
			truncated = true
			return
		}
		usedBytes += size
		evidence = append(evidence, item)
	}

	appendEvidence(&adminv1.IssueEvidence{
		Type:         "issue",
		Source:       issue.GetCategory().String(),
		SourceRef:    issue.GetId(),
		ObservedAt:   issue.GetLastObservedAt(),
		Freshness:    "fresh",
		Confidence:   "high",
		Summary:      limitEvidenceSummary(issue.GetLatestSummary()),
		RbacWithheld: rbacWithheld,
	})
	if strings.HasPrefix(issue.GetId(), "issue:") && s.issueEvidenceRepo != nil {
		issueID, parseErr := strconv.ParseInt(strings.TrimPrefix(issue.GetId(), "issue:"), 10, 64)
		if parseErr == nil {
			maxEvidenceItems := min(maxItems, 200)
			stored, evidenceErr := s.issueEvidenceRepo.Query(ctx).IssueEvidence.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("issue_id=?", issueID)).Order(field.NewUnsafeFieldRaw("observed_at DESC, id DESC")).Limit(maxEvidenceItems).Find()
			if evidenceErr != nil {
				return nil, evidenceErr
			}
			for _, item := range stored {
				rbacWithheld = rbacWithheld || item.RBACWithheld
				appendEvidence(&adminv1.IssueEvidence{Type: item.Type, Source: item.Source, SourceRef: item.SourceRef, ObservedAt: formatTime(item.ObservedAt), ResourceVersion: item.ResourceVersion, Freshness: item.Freshness, Confidence: item.Confidence, Summary: limitEvidenceSummary(item.Summary), RbacWithheld: item.RBACWithheld, Truncated: item.Truncated})
			}
		}
	}
	events, err := s.issueEvents(ctx, filter)
	if err != nil {
		return nil, err
	}
	for _, event := range events {
		appendEvidence(event)
	}
	changes, err := s.issueChanges(ctx, filter)
	if err != nil {
		return nil, err
	}
	for _, change := range changes {
		appendEvidence(change)
	}
	if len(evidence) == 0 {
		truncated = true
	}
	limitedBy := contextLimitReason(truncated, len(evidence), maxItems, usedBytes, maxBytes)
	if rbacWithheld && limitedBy == "" {
		limitedBy = "permission_denied"
	}
	return &adminv1.IssueContext{
		Issue:    issue,
		Evidence: evidence,
		Coverage: &adminv1.IssueCoverage{
			Complete:     !truncated && !rbacWithheld,
			RbacWithheld: rbacWithheld,
			Truncated:    truncated,
			LimitedBy:    limitedBy,
			GeneratedAt:  time.Now().UTC().Format(time.RFC3339Nano),
		},
	}, nil
}

// ExportIssueContext 导出经过权限过滤和预算限制的 Issue 调查证据包。
func (s *IssueCase) ExportIssueContext(ctx context.Context, req *adminv1.ExportIssueContextRequest) (*adminv1.IssueContextExport, error) {
	format := req.GetFormat()
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "markdown" {
		return nil, errorsx.InvalidArgument("导出格式必须为json或markdown")
	}
	contextData, err := s.GetIssueContext(ctx, &adminv1.GetIssueContextRequest{
		Id:                req.GetId(),
		MaxItems:          req.GetMaxItems(),
		MaxBytes:          req.GetMaxBytes(),
		TimeWindowSeconds: req.GetTimeWindowSeconds(),
		ResourceKinds:     req.GetResourceKinds(),
	})
	if err != nil {
		return nil, err
	}
	var content string
	var filename string
	switch format {
	case "json":
		var payload []byte
		payload, err = (protojson.MarshalOptions{Indent: "  ", UseProtoNames: true}).Marshal(contextData)
		if err != nil {
			return nil, err
		}
		content = string(payload)
		filename = "issue-" + safeExportName(req.GetId()) + ".json"
	case "markdown":
		content = issueContextMarkdown(contextData)
		filename = "issue-" + safeExportName(req.GetId()) + ".md"
	}
	return &adminv1.IssueContextExport{Format: format, Filename: filename, Content: content, Coverage: contextData.GetCoverage()}, nil
}

// UpdateIssueHandling 更新 Issue 的人工确认、抑制或恢复为待处理状态。
func (s *IssueCase) UpdateIssueHandling(ctx context.Context, req *adminv1.UpdateIssueHandlingRequest) (*adminv1.Issue, error) {
	identity, err := s.GetAuthInfo(ctx)
	if err != nil || identity == nil || identity.UserId <= 0 {
		return nil, errorsx.Unauthenticated("用户认证失败")
	}
	source, issueID, err := parseIssueID(req.GetId())
	if err != nil {
		return nil, err
	}
	if source != "issue" {
		return nil, errorsx.InvalidArgument("只有持久化异常项 支持人工处理")
	}
	if s.issueInfoRepo == nil || s.issueAckRepo == nil || s.tx == nil {
		return nil, errorsx.Internal("异常项投影服务暂不可用")
	}
	handlingStatus, err := issueHandlingStatus(req.GetStatus())
	if err != nil {
		return nil, err
	}
	if handlingStatus == issueHandlingSuppressed && req.GetReason() == "" {
		return nil, errorsx.InvalidArgument("抑制异常项 必须填写原因")
	}
	clusterIDs, err := s.authorizedClusterIDs(ctx)
	if err != nil {
		return nil, err
	}
	err = s.tx.Transaction(ctx, func(txCtx context.Context) error {
		issueQuery := s.issueInfoRepo.Query(txCtx).IssueInfo.WithContext(txCtx).Unscoped().Where(field.NewUnsafeFieldRaw("id=? AND cluster_id IN ?", issueID, clusterIDs)).Clauses(clause.Locking{Strength: "UPDATE"})
		issue, queryErr := issueQuery.First()
		if queryErr != nil {
			return queryErr
		}
		if issue.HandlingStatus == handlingStatus {
			return nil
		}
		now := time.Now().UTC()
		_, queryErr = issueQuery.Updates(map[string]any{"handling_status": handlingStatus, "updated_at": now})
		if queryErr != nil {
			return queryErr
		}
		_, queryErr = s.issueAckRepo.Query(txCtx).IssueAck.WithContext(txCtx).Where(field.NewUnsafeFieldRaw("issue_id=? AND ended_at IS NULL", issueID)).Updates(map[string]any{"ended_at": now})
		if queryErr != nil {
			return queryErr
		}
		if handlingStatus == issueHandlingOpen {
			return nil
		}
		return s.issueAckRepo.Query(txCtx).IssueAck.WithContext(txCtx).Create(&models.IssueAck{IssueID: issue.ID, TenantID: issue.TenantID, UserID: identity.UserId, Status: handlingStatus, Reason: req.GetReason(), StartedAt: now, CreatedAt: now})
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errorsx.ResourceNotFound("异常项不存在或无访问权限")
	}
	if err != nil {
		return nil, err
	}
	return s.GetIssue(ctx, &adminv1.GetIssueRequest{Id: req.GetId()})
}

type issueFilter struct {
	tenantID, projectID, clusterID, namespace, kind, keyword string
	category                                                 adminv1.IssueCategory
	severity                                                 commonv1.Severity
	lifecycleStatus                                          adminv1.IssueLifecycleStatus
	source                                                   string
	sourceID                                                 int64
	namespaceSet                                             bool
}

type contextFilter struct {
	clusterID, resourceUID, kind string
	from                         time.Time
	maxItems, maxBytes           int
	resourceKinds                []string
}

type issueCandidate struct {
	issue *adminv1.Issue
}

type alertIssueRow struct {
	ID              int64
	TenantID        int64
	ProjectID       int64
	ClusterID       int64
	ResourceUID     string
	APIGroup        string
	Kind            string
	Namespace       string
	Name            string
	RuleName        string
	Fingerprint     string
	Severity        int32
	Title           string
	Reason          string
	Message         string
	Evidence        string
	Status          int32
	ActiveKey       int32
	FirstObservedAt time.Time
	LastObservedAt  time.Time
	FiredAt         *time.Time
	ClosedAt        *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type resourceIssueRow struct {
	ID              int64
	TenantID        int64
	ProjectID       int64
	ClusterID       int64
	ResourceUID     string
	APIGroup        string
	Kind            string
	Namespace       string
	Name            string
	ResourceVersion string
	HealthStatus    int32
	HealthReason    string
	Summary         string
	ObservedAt      time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type assessmentIssueRow struct {
	ID          int64
	TenantID    int64
	ProjectID   int64
	ClusterID   int64
	ResourceUID string
	APIGroup    string
	Kind        string
	Namespace   string
	Name        string
	CheckCode   string
	Category    string
	Severity    int32
	Result      int32
	Message     string
	Evidence    string
	CreatedAt   time.Time
}

type eventEvidenceRow struct {
	ID              int64
	EventType       int32
	Reason          string
	Message         string
	ResourceVersion string
	LastOccurredAt  time.Time
	ObservedAt      time.Time
}

type changeEvidenceRow struct {
	ID              int64
	ResourceVersion string
	ChangeType      int32
	ChangedFields   string
	FieldDiffs      string
	Reason          string
	ObservedAt      time.Time
}

// collectIssues 从已有事实表派生当前 Issue，并在内存中完成跨来源排序。
func (s *IssueCase) collectIssues(ctx context.Context, filter issueFilter) ([]issueCandidate, int64, error) {
	candidates := make([]issueCandidate, 0)
	var total int64
	var err error
	if filter.category == adminv1.IssueCategory_ISSUE_CATEGORY_UNSPECIFIED || filter.category == adminv1.IssueCategory_ISSUE_CATEGORY_ALERT {
		var rows []alertIssueRow
		var count int64
		rows, count, err = s.alertIssues(ctx, filter)
		if err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			candidates = append(candidates, issueCandidate{issue: alertIssue(row)})
		}
		total += count
	}
	if filter.category == adminv1.IssueCategory_ISSUE_CATEGORY_UNSPECIFIED || filter.category == adminv1.IssueCategory_ISSUE_CATEGORY_RESOURCE_HEALTH {
		var rows []resourceIssueRow
		var count int64
		rows, count, err = s.resourceIssues(ctx, filter)
		if err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			candidates = append(candidates, issueCandidate{issue: resourceIssue(row)})
		}
		total += count
	}
	if filter.category == adminv1.IssueCategory_ISSUE_CATEGORY_UNSPECIFIED || filter.category == adminv1.IssueCategory_ISSUE_CATEGORY_ASSESSMENT {
		var rows []assessmentIssueRow
		var count int64
		rows, count, err = s.assessmentIssues(ctx, filter)
		if err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			candidates = append(candidates, issueCandidate{issue: assessmentIssue(row)})
		}
		total += count
	}
	sortIssueCandidates(candidates)
	return candidates, total, nil
}

// alertIssues 查询当前或历史告警，并将集群项目归属加入权限过滤。
func (s *IssueCase) alertIssues(ctx context.Context, filter issueFilter) ([]alertIssueRow, int64, error) {
	if filter.source != "" && filter.source != "alert" {
		return nil, 0, nil
	}
	query, err := readQuery(ctx, s.BaseCase, new(s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, readSpec{table: models.TableNameAlertRecord, project: false, includeRetired: true})
	if err != nil {
		return nil, 0, err
	}
	query = applyIssueFilter(query, filter, "alert")
	if filter.sourceID > 0 {
		query = query.Where(field.NewUnsafeFieldRaw("r.id=?", filter.sourceID))
	}
	query = applyAlertLifecycle(query, filter.lifecycleStatus)
	projection := `r.id, r.tenant_id, c.project_id, r.cluster_id, r.resource_uid, r.api_group, r.kind, r.namespace, r.name,
  r.rule_name, r.fingerprint, r.severity, r.title, r.reason, r.message, r.evidence, r.status, r.active_key,
  r.first_observed_at, r.last_observed_at, r.fired_at, r.closed_at, r.created_at, r.updated_at`
	var rows []alertIssueRow
	var total int64
	total, err = scanIssueRows(query, projection, "r.last_observed_at", &rows)
	return rows, total, err
}

// resourceIssues 查询当前资源健康异常投影。
func (s *IssueCase) resourceIssues(ctx context.Context, filter issueFilter) ([]resourceIssueRow, int64, error) {
	if filter.source != "" && filter.source != "resource" {
		return nil, 0, nil
	}
	query, err := readQuery(ctx, s.BaseCase, new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, readSpec{table: models.TableNameResourceInfo, project: false})
	if err != nil {
		return nil, 0, err
	}
	query = applyIssueFilter(query, filter, "resource")
	if filter.sourceID > 0 {
		query = query.Where(field.NewUnsafeFieldRaw("r.id=?", filter.sourceID))
	}
	query = query.Where(field.NewUnsafeFieldRaw("r.health_status IN ?", []int32{3, 4, 5, 6, 7}))
	query = applyResourceLifecycle(query, filter.lifecycleStatus)
	projection := `r.id, r.tenant_id, c.project_id, r.cluster_id, r.uid AS resource_uid, r.api_group, r.kind, r.namespace, r.name,
  r.resource_version, r.health_status, r.health_reason, r.summary, r.observed_at, r.created_at, r.updated_at`
	var rows []resourceIssueRow
	var total int64
	total, err = scanIssueRows(query, projection, "r.observed_at", &rows)
	return rows, total, err
}

// assessmentIssues 查询评估失败、关注和未知结果。
func (s *IssueCase) assessmentIssues(ctx context.Context, filter issueFilter) ([]assessmentIssueRow, int64, error) {
	if filter.source != "" && filter.source != "assessment" {
		return nil, 0, nil
	}
	query, err := readQuery(ctx, s.BaseCase, new(s.assessmentItemRepo.Query(ctx).AssessmentItem.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, readSpec{table: models.TableNameAssessmentItem, project: false, includeRetired: true})
	if err != nil {
		return nil, 0, err
	}
	query = applyIssueFilter(query, filter, "assessment")
	if filter.sourceID > 0 {
		query = query.Where(field.NewUnsafeFieldRaw("r.id=?", filter.sourceID))
	}
	query = query.Where(field.NewUnsafeFieldRaw("r.result IN ?", []int32{2, 3, 4}))
	query = applyAssessmentLifecycle(query, filter.lifecycleStatus)
	projection := `r.id, r.tenant_id, c.project_id, r.cluster_id, r.resource_uid, r.api_group, r.kind, r.namespace, r.name,
  r.check_code, r.category, r.severity, r.result, r.message, r.evidence, r.created_at`
	var rows []assessmentIssueRow
	var total int64
	total, err = scanIssueRows(query, projection, "r.created_at", &rows)
	return rows, total, err
}

// issueEvents 查询 Issue 关联的 Kubernetes 事件证据。
func (s *IssueCase) issueEvents(ctx context.Context, filter contextFilter) ([]*adminv1.IssueEvidence, error) {
	query, err := readQuery(ctx, s.BaseCase, new(s.resourceEventRepo.Query(ctx).ResourceEvent.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, readSpec{table: models.TableNameResourceEvent, project: false, includeRetired: true})
	if err != nil {
		return nil, err
	}
	query = query.Where(field.NewUnsafeFieldRaw("r.cluster_id=? AND r.observed_at>=?", filter.clusterID, filter.from))
	if filter.resourceUID != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.resource_uid=?", filter.resourceUID))
	}
	if filter.kind != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.kind=?", filter.kind))
	}
	if len(filter.resourceKinds) > 0 {
		query = query.Where(field.NewUnsafeFieldRaw("r.kind IN ?", filter.resourceKinds))
	}
	projection := `r.id, r.event_type, r.reason, r.message, '' AS resource_version, r.last_occurred_at, r.observed_at`
	var rows []eventEvidenceRow
	err = query.Select(field.NewUnsafeFieldRaw(projection)).Order(field.NewUnsafeFieldRaw("r.observed_at DESC, r.id DESC")).Limit(filter.maxItems + 1).Scan(&rows)
	if err != nil {
		return nil, err
	}
	evidence := make([]*adminv1.IssueEvidence, 0, min(len(rows), filter.maxItems))
	for _, row := range rows {
		evidence = append(evidence, &adminv1.IssueEvidence{Type: "resource_event", Source: "kubernetes_event", SourceRef: strconv.FormatInt(row.ID, 10), ObservedAt: formatTime(row.ObservedAt), Freshness: "fresh", Confidence: "high", Summary: limitEvidenceSummary(strings.TrimSpace(row.Reason + " " + row.Message))})
	}
	return evidence, nil
}

// issueChanges 查询 Issue 关联的资源变更证据。
func (s *IssueCase) issueChanges(ctx context.Context, filter contextFilter) ([]*adminv1.IssueEvidence, error) {
	query, err := readQuery(ctx, s.BaseCase, new(s.resourceChangeRepo.Query(ctx).ResourceChange.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, readSpec{table: models.TableNameResourceChange, project: false, includeRetired: true})
	if err != nil {
		return nil, err
	}
	query = query.Where(field.NewUnsafeFieldRaw("r.cluster_id=? AND r.observed_at>=?", filter.clusterID, filter.from))
	if filter.resourceUID != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.resource_uid=?", filter.resourceUID))
	}
	if filter.kind != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.kind=?", filter.kind))
	}
	if len(filter.resourceKinds) > 0 {
		query = query.Where(field.NewUnsafeFieldRaw("r.kind IN ?", filter.resourceKinds))
	}
	projection := `r.id, r.resource_version, r.change_type, r.changed_fields, r.field_diffs, r.reason, r.observed_at`
	var rows []changeEvidenceRow
	err = query.Select(field.NewUnsafeFieldRaw(projection)).Order(field.NewUnsafeFieldRaw("r.observed_at DESC, r.id DESC")).Limit(filter.maxItems + 1).Scan(&rows)
	if err != nil {
		return nil, err
	}
	evidence := make([]*adminv1.IssueEvidence, 0, min(len(rows), filter.maxItems))
	for _, row := range rows {
		summary := strings.TrimSpace(strings.Join([]string{row.Reason, row.ChangedFields, row.FieldDiffs}, " "))
		evidence = append(evidence, &adminv1.IssueEvidence{Type: "resource_change", Source: "resource_projection", SourceRef: strconv.FormatInt(row.ID, 10), ObservedAt: formatTime(row.ObservedAt), ResourceVersion: row.ResourceVersion, Freshness: "fresh", Confidence: "high", Summary: limitEvidenceSummary(summary)})
	}
	return evidence, nil
}

// applyIssueFilter 应用跨来源共享的权限后筛选条件。
func applyIssueFilter(query gen.Dao, filter issueFilter, source string) gen.Dao {
	if filter.tenantID != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.tenant_id=?", filter.tenantID))
	}
	if filter.projectID != "" {
		query = query.Where(field.NewUnsafeFieldRaw("c.project_id=?", filter.projectID))
	}
	if filter.clusterID != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.cluster_id=?", filter.clusterID))
	}
	if filter.namespaceSet {
		query = query.Where(field.NewUnsafeFieldRaw("r.namespace=?", filter.namespace))
	}
	if filter.kind != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.kind=?", filter.kind))
	}
	if filter.severity != commonv1.Severity_SEVERITY_UNSPECIFIED {
		query = query.Where(field.NewUnsafeFieldRaw("r.severity=?", int32(filter.severity)))
	}
	if filter.keyword != "" {
		fields := map[string][]string{
			"alert":      {"r.name", "r.title", "r.reason", "r.message", "r.kind"},
			"resource":   {"r.name", "r.kind", "r.health_reason"},
			"assessment": {"r.name", "r.check_code", "r.category", "r.message", "r.kind"},
		}[source]
		values := make([]any, 0, len(fields))
		conditions := make([]string, 0, len(fields))
		for _, column := range fields {
			conditions = append(conditions, column+" LIKE ?")
			values = append(values, "%"+filter.keyword+"%")
		}
		query = query.Where(field.NewUnsafeFieldRaw("("+strings.Join(conditions, " OR ")+")", values...))
	}
	return query
}

// applyAlertLifecycle 根据查询状态选择活动或已恢复告警。
func applyAlertLifecycle(query gen.Dao, status adminv1.IssueLifecycleStatus) gen.Dao {
	switch status {
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_RECOVERED:
		return query.Where(field.NewUnsafeFieldRaw("r.status IN ?", []int32{3, 4}))
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNKNOWN:
		return query.Where(field.NewUnsafeFieldRaw("1=0"))
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE:
		return query.Where(field.NewUnsafeFieldRaw("r.status=2 AND r.active_key=1"))
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNSPECIFIED:
		return query.Where(field.NewUnsafeFieldRaw("r.status IN ?", []int32{2, 3, 4}))
	default:
		return query.Where(field.NewUnsafeFieldRaw("1=0"))
	}
}

// applyResourceLifecycle 根据健康状态映射 Issue 生命周期。
func applyResourceLifecycle(query gen.Dao, status adminv1.IssueLifecycleStatus) gen.Dao {
	switch status {
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNKNOWN:
		return query.Where(field.NewUnsafeFieldRaw("r.health_status=7"))
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE:
		return query.Where(field.NewUnsafeFieldRaw("r.health_status IN ?", []int32{3, 4, 5, 6}))
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNSPECIFIED:
		return query.Where(field.NewUnsafeFieldRaw("r.health_status IN ?", []int32{3, 4, 5, 6, 7}))
	default:
		return query.Where(field.NewUnsafeFieldRaw("1=0"))
	}
}

// applyAssessmentLifecycle 根据检查结果映射 Issue 生命周期。
func applyAssessmentLifecycle(query gen.Dao, status adminv1.IssueLifecycleStatus) gen.Dao {
	switch status {
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNKNOWN:
		return query.Where(field.NewUnsafeFieldRaw("r.result=4"))
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE:
		return query.Where(field.NewUnsafeFieldRaw("r.result IN ?", []int32{2, 3}))
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNSPECIFIED:
		return query.Where(field.NewUnsafeFieldRaw("r.result IN ?", []int32{2, 3, 4}))
	default:
		return query.Where(field.NewUnsafeFieldRaw("1=0"))
	}
}

// scanIssueRows 对候选 Issue 先计数，再限制候选数量，避免调查接口无限读取数据库。
func scanIssueRows[T any](query gen.Dao, projection, orderColumn string, rows *[]T) (int64, error) {
	total, err := query.Count()
	if err != nil {
		return 0, err
	}
	err = query.Select(field.NewUnsafeFieldRaw(projection)).Order(field.NewUnsafeFieldRaw(orderColumn + " DESC, r.id DESC")).Limit(maxIssueCandidateCount).Scan(rows)
	return total, err
}

// issueFilterFromRequest 将协议条件转换为内部筛选条件。
func issueFilterFromRequest(req *adminv1.PageIssueRequest) issueFilter {
	filter := issueFilter{tenantID: req.GetTenantId(), projectID: req.GetProjectId(), clusterID: req.GetClusterId(), kind: req.GetKind(), keyword: req.GetKeyword(), category: req.GetCategory(), severity: req.GetSeverity(), lifecycleStatus: req.GetLifecycleStatus()}
	if req.Namespace != nil {
		filter.namespaceSet = true
		filter.namespace = req.GetNamespace()
	}
	return filter
}

// alertIssue 将告警事实转换为统一 Issue 投影。
func alertIssue(row alertIssueRow) *adminv1.Issue {
	lifecycle := adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE
	if row.Status != 2 || row.ActiveKey != 1 {
		lifecycle = adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_RECOVERED
	}
	summary := strings.TrimSpace(strings.Join([]string{row.Title, row.Reason, row.Message}, " "))
	return newIssue("alert", row.ID, row.TenantID, row.ProjectID, row.ClusterID, row.ResourceUID, row.APIGroup, row.Kind, row.Namespace, row.Name, adminv1.IssueCategory_ISSUE_CATEGORY_ALERT, row.Reason, row.Severity, lifecycle, row.Fingerprint, row.FirstObservedAt, row.LastObservedAt, row.ClosedAt, 1, summary, row.Evidence, row.CreatedAt, row.UpdatedAt)
}

// resourceIssue 将资源健康事实转换为统一 Issue 投影。
func resourceIssue(row resourceIssueRow) *adminv1.Issue {
	severity := int32(2)
	if row.HealthStatus == 4 || row.HealthStatus == 6 {
		severity = 3
	}
	lifecycle := adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE
	if row.HealthStatus == 7 {
		lifecycle = adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNKNOWN
	}
	category := adminv1.IssueCategory_ISSUE_CATEGORY_RESOURCE_HEALTH
	return newIssue("resource", row.ID, row.TenantID, row.ProjectID, row.ClusterID, row.ResourceUID, row.APIGroup, row.Kind, row.Namespace, row.Name, category, row.HealthReason, severity, lifecycle, issueFingerprint(row.TenantID, row.ProjectID, row.ClusterID, row.ResourceUID, row.Kind, int32(category), row.HealthReason), row.ObservedAt, row.ObservedAt, nil, 1, strings.TrimSpace(row.HealthReason+" "+row.Summary), "resource:"+strconv.FormatInt(row.ID, 10), row.CreatedAt, row.UpdatedAt)
}

// assessmentIssue 将评估事实转换为统一 Issue 投影。
func assessmentIssue(row assessmentIssueRow) *adminv1.Issue {
	lifecycle := adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE
	if row.Result == 4 {
		lifecycle = adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNKNOWN
	}
	category := adminv1.IssueCategory_ISSUE_CATEGORY_ASSESSMENT
	return newIssue("assessment", row.ID, row.TenantID, row.ProjectID, row.ClusterID, row.ResourceUID, row.APIGroup, row.Kind, row.Namespace, row.Name, category, row.CheckCode, row.Severity, lifecycle, issueFingerprint(row.TenantID, row.ProjectID, row.ClusterID, row.ResourceUID, row.Kind, int32(category), row.CheckCode), row.CreatedAt, row.CreatedAt, nil, 1, row.Message, "assessment:"+strconv.FormatInt(row.ID, 10), row.CreatedAt, row.CreatedAt)
}

// newIssue 统一构造 Issue，并固定输出时间和证据状态。
func newIssue(source string, id, tenantID, projectID, clusterID int64, uid, apiGroup, kind, namespace, name string, category adminv1.IssueCategory, code string, severity int32, lifecycle adminv1.IssueLifecycleStatus, fingerprint string, firstObserved, lastObserved time.Time, recovered *time.Time, occurrenceCount int64, summary, evidenceID string, createdAt, updatedAt time.Time) *adminv1.Issue {
	return &adminv1.Issue{
		Id:                source + ":" + strconv.FormatInt(id, 10),
		TenantId:          strconv.FormatInt(tenantID, 10),
		ProjectId:         strconv.FormatInt(projectID, 10),
		ClusterId:         strconv.FormatInt(clusterID, 10),
		ResourceUid:       uid,
		ApiGroup:          apiGroup,
		Kind:              kind,
		Namespace:         namespace,
		Name:              name,
		Category:          category,
		Code:              code,
		Severity:          commonv1.Severity(severity),
		LifecycleStatus:   lifecycle,
		HandlingStatus:    adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_OPEN,
		Fingerprint:       fingerprint,
		DetectorVersion:   "derived-v1",
		FirstObservedAt:   formatTime(firstObserved),
		LastObservedAt:    formatTime(lastObserved),
		LastRecoveredAt:   formatOptionalTime(recovered),
		OccurrenceCount:   occurrenceCount,
		LatestSummary:     limitEvidenceSummary(summary),
		LatestEvidenceId:  evidenceID,
		EvidenceComplete:  true,
		EvidenceTruncated: false,
		CreatedAt:         formatTime(createdAt),
		UpdatedAt:         formatTime(updatedAt),
	}
}

// sortIssueCandidates 按严重度、观测时间和稳定ID排序，保证跨来源结果稳定。
func sortIssueCandidates(items []issueCandidate) {
	for i := 1; i < len(items); i++ {
		current := items[i]
		j := i
		for j > 0 && issueBefore(current.issue, items[j-1].issue) {
			items[j] = items[j-1]
			j--
		}
		items[j] = current
	}
}

// issueBefore 判断两个 Issue 的排序优先级。
func issueBefore(left, right *adminv1.Issue) bool {
	if left.GetSeverity() != right.GetSeverity() {
		return left.GetSeverity() > right.GetSeverity()
	}
	if left.GetLastObservedAt() != right.GetLastObservedAt() {
		return left.GetLastObservedAt() > right.GetLastObservedAt()
	}
	return left.GetId() < right.GetId()
}

// parseIssueID 解析 source:id 形式的稳定 Issue 标识。
func parseIssueID(value string) (string, int64, error) {
	source, idText, ok := strings.Cut(value, ":")
	if !ok || (source != "issue" && source != "alert" && source != "resource" && source != "assessment") {
        return "", 0, errorsx.InvalidArgument("异常项ID格式无效")
	}
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil || id <= 0 {
        return "", 0, errorsx.InvalidArgument("异常项ID格式无效")
	}
	return source, id, nil
}

// pagePersistentIssues 查询已完成重算的持久化异常项；没有投影时返回 persistent=false 触发兼容回退。
func (s *IssueCase) pagePersistentIssues(ctx context.Context, filter issueFilter, page, pageSize int) ([]*adminv1.Issue, int64, bool, error) {
	if s.issueInfoRepo == nil || s.checkpointRepo == nil {
		return nil, 0, false, nil
	}
	clusterIDs, err := s.authorizedClusterIDs(ctx)
	if err != nil {
		return nil, 0, false, err
	}
	if filter.clusterID != "" {
		clusterID, parseErr := strconv.ParseInt(filter.clusterID, 10, 64)
		if parseErr != nil {
			return nil, 0, true, nil
		}
		if !containsInt64(clusterIDs, clusterID) {
			return []*adminv1.Issue{}, 0, true, nil
		}
		clusterIDs = []int64{clusterID}
	}
	var tenantID, projectID int64
	if filter.tenantID != "" {
		tenantID, err = strconv.ParseInt(filter.tenantID, 10, 64)
		if err != nil || tenantID <= 0 {
			return []*adminv1.Issue{}, 0, true, nil
		}
	}
	if filter.projectID != "" {
		projectID, err = strconv.ParseInt(filter.projectID, 10, 64)
		if err != nil || projectID <= 0 {
			return []*adminv1.Issue{}, 0, true, nil
		}
	}
	checkpointQuery := s.checkpointRepo.Query(ctx).CollectorCheckpoint.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("cluster_id IN ? AND kind <> ?", clusterIDs, "__cluster__"))
	if tenantID > 0 {
		checkpointQuery = checkpointQuery.Where(field.NewUnsafeFieldRaw("tenant_id=?", tenantID))
	}
	if projectID > 0 {
		checkpointQuery = checkpointQuery.Where(field.NewUnsafeFieldRaw("project_id=?", projectID))
	}
	var checkpoints []struct {
		ClusterID int64
		Status    string
	}
	err = checkpointQuery.Select(field.NewUnsafeFieldRaw("cluster_id,status")).Scan(&checkpoints)
	if err != nil {
		return nil, 0, false, err
	}
	ready := make(map[int64]bool, len(clusterIDs))
	seen := make(map[int64]bool, len(clusterIDs))
	for _, clusterID := range clusterIDs {
		ready[clusterID] = true
	}
	for _, checkpoint := range checkpoints {
		if _, ok := ready[checkpoint.ClusterID]; !ok {
			continue
		}
		seen[checkpoint.ClusterID] = true
		if checkpoint.Status != "ready" && checkpoint.Status != "deleted" {
			ready[checkpoint.ClusterID] = false
		}
	}
	for _, clusterID := range clusterIDs {
		if !seen[clusterID] || !ready[clusterID] {
			return nil, 0, false, nil
		}
	}
	issueQuery := s.issueInfoRepo.Query(ctx).IssueInfo.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("cluster_id IN ?", clusterIDs))
	if tenantID > 0 {
		issueQuery = issueQuery.Where(field.NewUnsafeFieldRaw("tenant_id=?", tenantID))
	}
	if projectID > 0 {
		issueQuery = issueQuery.Where(field.NewUnsafeFieldRaw("project_id=?", projectID))
	}
	if category := int32(filter.category); category > 0 {
		issueQuery = issueQuery.Where(field.NewUnsafeFieldRaw("category=?", category))
	}
	if severity := int32(filter.severity); severity > 0 {
		issueQuery = issueQuery.Where(field.NewUnsafeFieldRaw("severity=?", severity))
	}
	if lifecycle := persistentLifecycle(filter.lifecycleStatus); lifecycle != "" {
		issueQuery = issueQuery.Where(field.NewUnsafeFieldRaw("lifecycle_status=?", lifecycle))
	}
	if filter.namespace != "" {
		issueQuery = issueQuery.Where(field.NewUnsafeFieldRaw("namespace=?", filter.namespace))
	}
	if filter.kind != "" {
		issueQuery = issueQuery.Where(field.NewUnsafeFieldRaw("kind=?", filter.kind))
	}
	if filter.keyword != "" {
		keyword := "%" + filter.keyword + "%"
		issueQuery = issueQuery.Where(field.NewUnsafeFieldRaw("(name LIKE ? OR kind LIKE ? OR code LIKE ? OR latest_summary LIKE ?)", keyword, keyword, keyword, keyword))
	}
	total, err := issueQuery.Count()
	if err != nil {
		return nil, 0, false, err
	}
	rows, err := issueQuery.Order(field.NewUnsafeFieldRaw("severity DESC, last_observed_at DESC, id ASC")).Offset((page - 1) * pageSize).Limit(pageSize).Find()
	if err != nil {
		return nil, 0, false, err
	}
	items := make([]*adminv1.Issue, 0, len(rows))
	for _, row := range rows {
		items = append(items, persistentIssue(*row))
	}
	return items, total, true, nil
}

// getPersistentIssue 查询一个持久化异常项 并重新校验当前用户的集群权限。
func (s *IssueCase) getPersistentIssue(ctx context.Context, id int64) (*adminv1.Issue, bool, error) {
	if s.issueInfoRepo == nil {
		return nil, false, nil
	}
	clusterIDs, err := s.authorizedClusterIDs(ctx)
	if err != nil {
		return nil, false, err
	}
	row, err := s.issueInfoRepo.Query(ctx).IssueInfo.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("id=? AND cluster_id IN ?", id, clusterIDs)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return persistentIssue(*row), true, nil
}

// authorizedClusterIDs 返回当前用户可以查询 集群洞察 投影的活动集群。
func (s *IssueCase) authorizedClusterIDs(ctx context.Context) ([]int64, error) {
	query, err := projectQuery(ctx, s.BaseCase, s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).Unscoped().As("c"), "c")
	if err != nil {
		return nil, err
	}
	var rows []struct{ ID int64 }
	err = query.Select(field.NewUnsafeFieldRaw("c.id")).Where(field.NewUnsafeFieldRaw("c.status=1 AND c.deleted_at=0")).Scan(&rows)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids, nil
}

// issueHandlingStatus 将协议枚举转换为持久化处理状态。
func issueHandlingStatus(status adminv1.IssueHandlingStatus) (string, error) {
	switch status {
	case adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_OPEN:
		return issueHandlingOpen, nil
	case adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_ACKNOWLEDGED:
		return issueHandlingAcknowledged, nil
	case adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_SUPPRESSED:
		return issueHandlingSuppressed, nil
	default:
		return "", errorsx.InvalidArgument("人工处理状态无效")
	}
}

// persistentLifecycle 将协议生命周期转换为持久化状态。
func persistentLifecycle(status adminv1.IssueLifecycleStatus) string {
	switch status {
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE:
		return "active"
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_RECOVERED:
		return "recovered"
	case adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNKNOWN:
		return "unknown"
	default:
		return ""
	}
}

// persistentIssue 将数据层 Issue 投影转换为管理端协议。
func persistentIssue(row models.IssueInfo) *adminv1.Issue {
	category := adminv1.IssueCategory(row.Category)
	lifecycle := adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_UNKNOWN
	switch row.LifecycleStatus {
	case "active":
		lifecycle = adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE
	case "recovered":
		lifecycle = adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_RECOVERED
	}
	handling := adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_OPEN
	switch row.HandlingStatus {
	case "acknowledged":
		handling = adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_ACKNOWLEDGED
	case "suppressed":
		handling = adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_SUPPRESSED
	}
	return &adminv1.Issue{
		Id: "issue:" + strconv.FormatInt(row.ID, 10), TenantId: strconv.FormatInt(row.TenantID, 10), ProjectId: strconv.FormatInt(row.ProjectID, 10), ClusterId: strconv.FormatInt(row.ClusterID, 10), ResourceUid: row.ResourceUID, ApiGroup: row.APIGroup, Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, Category: category, Code: row.Code, Severity: commonv1.Severity(row.Severity), LifecycleStatus: lifecycle, HandlingStatus: handling, Fingerprint: row.Fingerprint, DetectorVersion: row.DetectorVersion, FirstObservedAt: formatTime(row.FirstObservedAt), LastObservedAt: formatTime(row.LastObservedAt), LastRecoveredAt: formatOptionalTime(row.LastRecoveredAt), OccurrenceCount: row.OccurrenceCount, LatestSummary: limitEvidenceSummary(row.LatestSummary), LatestEvidenceId: strconv.FormatInt(row.LatestEvidenceID, 10), EvidenceComplete: row.EvidenceComplete, EvidenceTruncated: row.EvidenceTruncated, UnknownReason: row.UnknownReason, CreatedAt: formatTime(row.CreatedAt), UpdatedAt: formatTime(row.UpdatedAt),
	}
}

// containsInt64 判断切片中是否包含指定集群 ID。
func containsInt64(values []int64, target int64) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// issueFingerprint 根据租户、项目、集群、UID、类型、诊断类别和诊断原因生成稳定指纹。
func issueFingerprint(tenantID, projectID, clusterID int64, resourceUID, kind string, category int32, code string) string {
	value := fmt.Sprintf("%d\x00%d\x00%d\x00%s\x00%s\x00%d\x00%s", tenantID, projectID, clusterID, resourceUID, normalizeIssuePart(kind), category, normalizeIssuePart(code))
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

// formatTime 统一输出 UTC RFC3339Nano 时间。
func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

// formatOptionalTime 输出可选的恢复时间。
func formatOptionalTime(value *time.Time) string {
	if value == nil {
		return ""
	}
	return formatTime(*value)
}

// limitEvidenceSummary 防止历史证据中的异常长文本突破 MCP/SSE 预算。
func limitEvidenceSummary(value string) string {
	if len(value) <= maxEvidenceSummaryBytes {
		return value
	}
	value = value[:maxEvidenceSummaryBytes]
	for len(value) > 0 && !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

// normalizeIssuePart 规范化参与 Issue 指纹的类型和原因，避免大小写或首尾空白造成重复 Issue。
func normalizeIssuePart(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// evidenceSize 估算一条证据的预算占用，不序列化完整 protobuf 避免额外分配。
func evidenceSize(item *adminv1.IssueEvidence) int {
	return len(item.GetType()) + len(item.GetSource()) + len(item.GetSourceRef()) + len(item.GetObservedAt()) + len(item.GetResourceVersion()) + len(item.GetFreshness()) + len(item.GetConfidence()) + len(item.GetSummary()) + 64
}

// contextLimitReason 生成可解释的调查截断原因。
func contextLimitReason(truncated bool, count, maxItems, usedBytes, maxBytes int) string {
	if !truncated {
		return ""
	}
	if count >= maxItems {
		return "max_items"
	}
	if usedBytes >= maxBytes {
		return "max_bytes"
	}
	return "source_limit"
}

// issueContextMarkdown 将结构化证据上下文渲染为便于人工和 Agent 阅读的 Markdown。
func issueContextMarkdown(contextData *adminv1.IssueContext) string {
	issue := contextData.GetIssue()
	var builder strings.Builder
	builder.WriteString("# Kubernetes 异常项 调查证据包\n\n")
	builder.WriteString("> 本文件仅包含平台已授权、已脱敏且受预算限制的证据，不代表 AI 已完成诊断。\n\n")
	builder.WriteString("## 异常项\n\n")
	builder.WriteString("- ID: " + issue.GetId() + "\n")
	builder.WriteString("- Resource: " + strings.Trim(strings.Join([]string{issue.GetNamespace(), issue.GetKind() + "/" + issue.GetName()}, "/"), "/") + "\n")
	builder.WriteString("- Severity: " + issue.GetSeverity().String() + "\n")
	builder.WriteString("- Lifecycle: " + issue.GetLifecycleStatus().String() + "\n")
	builder.WriteString("- Observed: " + issue.GetLastObservedAt() + "\n")
	builder.WriteString("- Summary: " + limitEvidenceSummary(issue.GetLatestSummary()) + "\n\n")
	builder.WriteString("## Coverage\n\n")
	coverage := contextData.GetCoverage()
	builder.WriteString("- Complete: " + strconv.FormatBool(coverage.GetComplete()) + "\n")
	builder.WriteString("- RBAC withheld: " + strconv.FormatBool(coverage.GetRbacWithheld()) + "\n")
	builder.WriteString("- Truncated: " + strconv.FormatBool(coverage.GetTruncated()) + "\n")
	if coverage.GetLimitedBy() != "" {
		builder.WriteString("- Limited by: " + coverage.GetLimitedBy() + "\n")
	}
	builder.WriteString("- Generated at: " + coverage.GetGeneratedAt() + "\n\n")
	builder.WriteString("## Evidence\n\n")
	for _, evidence := range contextData.GetEvidence() {
		builder.WriteString("### " + evidence.GetType() + " · " + evidence.GetSource() + "\n\n")
		builder.WriteString("- Reference: " + evidence.GetSourceRef() + "\n")
		builder.WriteString("- Observed: " + evidence.GetObservedAt() + "\n")
		if evidence.GetResourceVersion() != "" {
			builder.WriteString("- Resource version: " + evidence.GetResourceVersion() + "\n")
		}
		builder.WriteString("- Freshness: " + evidence.GetFreshness() + "\n")
		builder.WriteString("- Confidence: " + evidence.GetConfidence() + "\n")
		builder.WriteString("- Summary: " + limitEvidenceSummary(evidence.GetSummary()) + "\n\n")
	}
	return builder.String()
}

// safeExportName 仅保留稳定标识中的安全字符，避免导出文件名穿越目录。
func safeExportName(value string) string {
	var builder strings.Builder
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' {
			builder.WriteRune(char)
		}
	}
	if builder.Len() == 0 {
		return "export"
	}
	return builder.String()
}
