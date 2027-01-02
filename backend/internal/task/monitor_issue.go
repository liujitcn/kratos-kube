package task

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"gorm.io/gen/field"
	"gorm.io/gorm"
)

type issueFact struct {
	SourceType, EvidenceType, EvidenceSource, EvidenceRef string
	SourceID                                              int64
	ResourceUID, APIGroup, Kind, Namespace, Name          string
	Category, Severity                                    int32
	Code, LifecycleStatus, Summary, ResourceVersion       string
	Fingerprint                                           string
	ObservedAt                                            time.Time
	RecoveredAt                                           *time.Time
	EvidenceComplete, RBACWithheld, Truncated             bool
	UnknownReason                                         string
}

// ReconcileCluster 根据已有事实表重算一个集群的 Issue 当前投影、occurrence 和 evidence。
func (s *MonitorTask) ReconcileCluster(ctx context.Context, cluster clusterScope, complete bool, now time.Time) error {
	if s.tx == nil || s.issueInfoRepo == nil || s.issueOccurrenceRepo == nil || s.issueEvidenceRepo == nil {
		return errors.New("issue 投影仓储未初始化")
	}
	return s.tx.Transaction(ctx, func(txCtx context.Context) error {
		err := s.lockProjectionCluster(txCtx, cluster)
		if err != nil {
			return err
		}
		var facts []issueFact
		facts, err = s.readIssueFacts(txCtx, cluster)
		if err != nil {
			return err
		}
		facts = latestIssueFacts(facts, cluster)
		var current []*models.IssueInfo
		current, err = s.issueInfoRepo.Query(txCtx).IssueInfo.WithContext(txCtx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID)).Find()
		if err != nil {
			return err
		}
		byFingerprint := make(map[string]*models.IssueInfo, len(current))
		for _, issue := range current {
			byFingerprint[issue.Fingerprint] = issue
		}
		seen := make(map[string]struct{}, len(facts))
		for _, fact := range facts {
			seen[fact.Fingerprint] = struct{}{}
			issue, ok := byFingerprint[fact.Fingerprint]
			if !ok {
				issue = &models.IssueInfo{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ClusterID, SourceType: fact.SourceType, SourceID: fact.SourceID, ResourceUID: fact.ResourceUID, APIGroup: fact.APIGroup, Kind: fact.Kind, Namespace: fact.Namespace, Name: fact.Name, Category: fact.Category, Code: fact.Code, Severity: fact.Severity, LifecycleStatus: fact.LifecycleStatus, HandlingStatus: "open", Fingerprint: fact.Fingerprint, DetectorVersion: "reconciler-v1", FirstObservedAt: fact.ObservedAt, LastObservedAt: fact.ObservedAt, OccurrenceCount: 1, LatestSummary: fact.Summary, EvidenceComplete: fact.EvidenceComplete, EvidenceTruncated: fact.Truncated, UnknownReason: fact.UnknownReason, CreatedAt: now, UpdatedAt: now}
				if fact.RecoveredAt != nil {
					issue.LastRecoveredAt = fact.RecoveredAt
				}
				if err = s.issueInfoRepo.Query(txCtx).IssueInfo.WithContext(txCtx).Create(issue); err != nil {
					return err
				}
				byFingerprint[fact.Fingerprint] = issue
				if err = s.issueOccurrenceRepo.Query(txCtx).IssueOccurrence.WithContext(txCtx).Create(&models.IssueOccurrence{IssueID: issue.ID, Sequence: 1, LifecycleStatus: fact.LifecycleStatus, FirstObservedAt: fact.ObservedAt, LastObservedAt: fact.ObservedAt, RecoveredAt: fact.RecoveredAt, Summary: fact.Summary, CreatedAt: now, UpdatedAt: now}); err != nil {
					return err
				}
			} else {
				if issue.LifecycleStatus != fact.LifecycleStatus {
					issue.OccurrenceCount++
					issue.LastRecoveredAt = fact.RecoveredAt
					if err = s.issueOccurrenceRepo.Query(txCtx).IssueOccurrence.WithContext(txCtx).Create(&models.IssueOccurrence{IssueID: issue.ID, Sequence: issue.OccurrenceCount, LifecycleStatus: fact.LifecycleStatus, FirstObservedAt: fact.ObservedAt, LastObservedAt: fact.ObservedAt, RecoveredAt: fact.RecoveredAt, Summary: fact.Summary, CreatedAt: now, UpdatedAt: now}); err != nil {
						return err
					}
				} else {
					_, err = s.issueOccurrenceRepo.Query(txCtx).IssueOccurrence.WithContext(txCtx).Where(field.NewUnsafeFieldRaw("issue_id=? AND sequence=?", issue.ID, issue.OccurrenceCount)).Updates(map[string]any{"last_observed_at": fact.ObservedAt, "summary": fact.Summary, "updated_at": now})
					if err != nil {
						return err
					}
				}
				issue.SourceType, issue.SourceID = fact.SourceType, fact.SourceID
				issue.ResourceUID, issue.APIGroup, issue.Kind, issue.Namespace, issue.Name = fact.ResourceUID, fact.APIGroup, fact.Kind, fact.Namespace, fact.Name
				issue.Category, issue.Code, issue.Severity, issue.LifecycleStatus = fact.Category, fact.Code, fact.Severity, fact.LifecycleStatus
				issue.LastObservedAt, issue.LatestSummary = fact.ObservedAt, fact.Summary
				issue.EvidenceComplete, issue.EvidenceTruncated, issue.UnknownReason = fact.EvidenceComplete, fact.Truncated, fact.UnknownReason
				issue.UpdatedAt = now
			}
			var evidence *models.IssueEvidence
			evidence, err = s.issueEvidenceRepo.Query(txCtx).IssueEvidence.WithContext(txCtx).Where(field.NewUnsafeFieldRaw("issue_id=? AND type=? AND source_ref=? AND observed_at=?", issue.ID, fact.EvidenceType, fact.EvidenceRef, fact.ObservedAt)).First()
			if errors.Is(err, gorm.ErrRecordNotFound) {
				evidence = &models.IssueEvidence{IssueID: issue.ID, Type: fact.EvidenceType, Source: fact.EvidenceSource, SourceRef: fact.EvidenceRef, ObservedAt: fact.ObservedAt, ResourceVersion: fact.ResourceVersion, Freshness: "fresh", Confidence: "high", CoverageComplete: fact.EvidenceComplete, RBACWithheld: fact.RBACWithheld, Truncated: fact.Truncated, Summary: fact.Summary, CreatedAt: now}
				err = s.issueEvidenceRepo.Query(txCtx).IssueEvidence.WithContext(txCtx).Create(evidence)
			} else if err == nil {
				_, err = s.issueEvidenceRepo.Query(txCtx).IssueEvidence.WithContext(txCtx).Where(field.NewUnsafeFieldRaw("id=?", evidence.ID)).Updates(map[string]any{"summary": fact.Summary, "coverage_complete": fact.EvidenceComplete, "rbac_withheld": fact.RBACWithheld, "truncated": fact.Truncated, "resource_version": fact.ResourceVersion})
			}
			if err != nil {
				return err
			}
			updates := map[string]any{"source_type": issue.SourceType, "source_id": issue.SourceID, "resource_uid": issue.ResourceUID, "api_group": issue.APIGroup, "kind": issue.Kind, "namespace": issue.Namespace, "name": issue.Name, "category": issue.Category, "code": issue.Code, "severity": issue.Severity, "lifecycle_status": issue.LifecycleStatus, "last_observed_at": issue.LastObservedAt, "occurrence_count": issue.OccurrenceCount, "latest_summary": issue.LatestSummary, "latest_evidence_id": evidence.ID, "evidence_complete": issue.EvidenceComplete, "evidence_truncated": issue.EvidenceTruncated, "unknown_reason": issue.UnknownReason, "updated_at": now}
			if fact.RecoveredAt != nil {
				updates["last_recovered_at"] = fact.RecoveredAt
			}
			_, err = s.issueInfoRepo.Query(txCtx).IssueInfo.WithContext(txCtx).Where(field.NewUnsafeFieldRaw("id=?", issue.ID)).Updates(updates)
			if err != nil {
				return err
			}
		}
		for _, issue := range current {
			if _, ok := seen[issue.Fingerprint]; ok || issue.LifecycleStatus == "recovered" {
				continue
			}
			status := "unknown"
			unknownReason := "collector coverage incomplete"
			var recoveredAt *time.Time
			updates := map[string]any{"lifecycle_status": status, "last_observed_at": now, "updated_at": now, "unknown_reason": unknownReason}
			if complete {
				status = "recovered"
				recoveredAt = &now
				updates = map[string]any{"lifecycle_status": status, "last_observed_at": now, "last_recovered_at": now, "updated_at": now, "unknown_reason": ""}
			}
			if issue.LifecycleStatus == status {
				continue
			}
			issue.OccurrenceCount++
			if err = s.issueOccurrenceRepo.Query(txCtx).IssueOccurrence.WithContext(txCtx).Create(&models.IssueOccurrence{IssueID: issue.ID, Sequence: issue.OccurrenceCount, LifecycleStatus: status, FirstObservedAt: now, LastObservedAt: now, RecoveredAt: recoveredAt, Summary: issue.LatestSummary, CreatedAt: now, UpdatedAt: now}); err != nil {
				return err
			}
			updates["occurrence_count"] = issue.OccurrenceCount
			_, err = s.issueInfoRepo.Query(txCtx).IssueInfo.WithContext(txCtx).Where(field.NewUnsafeFieldRaw("id=?", issue.ID)).Updates(updates)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// readIssueFacts 读取告警、资源健康和评估事实并统一为 Issue 检测结果。
func (s *MonitorTask) readIssueFacts(ctx context.Context, cluster clusterScope) ([]issueFact, error) {
	var facts []issueFact
	var collections []struct {
		APIGroup string
		Kind     string
		Status   int32
	}
	if s.resourceCollectionRepo == nil || s.resourceInfoRepo == nil || s.alertRecordRepo == nil || s.assessmentItemRepo == nil {
		return nil, errors.New("issue 事实仓储未初始化")
	}
	collectionQuery := s.resourceCollectionRepo.Query(ctx).ResourceCollection.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=?", cluster.TenantID, cluster.ClusterID))
	err := collectionQuery.Select(field.NewUnsafeFieldRaw("api_group,kind,status")).Scan(&collections)
	if err != nil {
		return nil, err
	}
	collectionStatus := make(map[string]int32, len(collections))
	for _, collection := range collections {
		key := collection.APIGroup + "\x00" + collection.Kind
		if collection.Status == 4 || collectionStatus[key] == 0 {
			collectionStatus[key] = collection.Status
		}
	}
	var resources []struct {
		ID, TenantID, ClusterID                                                              int64
		ResourceUID, APIGroup, Kind, Namespace, Name, ResourceVersion, HealthReason, Summary string
		HealthStatus                                                                         int32
		ObservedAt                                                                           time.Time
	}
	resourceQuery := s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=? AND removed_at IS NULL AND health_status IN ?", cluster.TenantID, cluster.ClusterID, []int32{3, 4, 5, 6, 7}))
	err = resourceQuery.Select(field.NewUnsafeFieldRaw("id,tenant_id,cluster_id,uid AS resource_uid,api_group,kind,namespace,name,resource_version,health_status,health_reason,summary,observed_at")).Scan(&resources)
	if err != nil {
		return nil, err
	}
	for _, row := range resources {
		lifecycle, severity := "active", int32(2)
		switch row.HealthStatus {
		case 7:
			lifecycle, severity = "unknown", 1
		case 4, 6:
			severity = 3
		}
		code := row.HealthReason
		if code == "" {
			code = "resource_health"
		}
		rbacWithheld := collectionStatus[row.APIGroup+"\x00"+row.Kind] == 4
		unknownReason := ""
		if rbacWithheld {
			lifecycle, severity, unknownReason = "unknown", 1, "permission_denied"
		}
		facts = append(facts, newIssueFact("resource", row.ID, row.ResourceUID, row.APIGroup, row.Kind, row.Namespace, row.Name, 1, severity, code, lifecycle, row.Summary, row.ResourceVersion, row.ObservedAt, nil, !rbacWithheld && lifecycle != "unknown", rbacWithheld, rbacWithheld, unknownReason))
	}
	var alerts []struct {
		ID, TenantID, ClusterID, Severity                                                    int64
		ResourceUID, APIGroup, Kind, Namespace, Name, Fingerprint, RuleName, Reason, Message string
		Status, ActiveKey                                                                    int32
		FirstObservedAt, LastObservedAt                                                      time.Time
		ClosedAt                                                                             *time.Time
	}
	alertQuery := s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=? AND status IN ?", cluster.TenantID, cluster.ClusterID, []int32{2, 3, 4}))
	err = alertQuery.Select(field.NewUnsafeFieldRaw("id,tenant_id,cluster_id,severity,resource_uid,api_group,kind,namespace,name,fingerprint,rule_name,reason,message,status,active_key,first_observed_at,last_observed_at,closed_at")).Scan(&alerts)
	if err != nil {
		return nil, err
	}
	for _, row := range alerts {
		lifecycle := "recovered"
		observed := row.LastObservedAt
		recovered := row.ClosedAt
		if row.Status == 2 && row.ActiveKey == 1 {
			lifecycle, recovered = "active", nil
		}
		code := row.RuleName
		if code == "" {
			code = row.Reason
		}
		facts = append(facts, newIssueFact("alert", row.ID, row.ResourceUID, row.APIGroup, row.Kind, row.Namespace, row.Name, 2, int32(row.Severity), code, lifecycle, firstNonEmpty(row.Message, row.Reason), "", observed, recovered, true, false, false, ""))
	}
	var assessments []struct {
		ID, TenantID, ClusterID, Severity                                int64
		ResourceUID, APIGroup, Kind, Namespace, Name, CheckCode, Message string
		Result                                                           int32
		CreatedAt                                                        time.Time
	}
	assessmentQuery := s.assessmentItemRepo.Query(ctx).AssessmentItem.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=? AND result IN ?", cluster.TenantID, cluster.ClusterID, []int32{2, 3, 4}))
	err = assessmentQuery.Select(field.NewUnsafeFieldRaw("id,tenant_id,cluster_id,severity,resource_uid,api_group,kind,namespace,name,check_code,message,result,created_at")).Scan(&assessments)
	if err != nil {
		return nil, err
	}
	for _, row := range assessments {
		lifecycle := "active"
		if row.Result == 4 {
			lifecycle = "unknown"
		}
		facts = append(facts, newIssueFact("assessment", row.ID, row.ResourceUID, row.APIGroup, row.Kind, row.Namespace, row.Name, 3, int32(row.Severity), row.CheckCode, lifecycle, row.Message, "", row.CreatedAt, nil, lifecycle != "unknown", lifecycle == "unknown", false, ""))
	}
	return facts, nil
}

// newIssueFact 统一构建各来源的异常事实及证据引用。
func newIssueFact(source string, sourceID int64, uid, apiGroup, kind, namespace, name string, category, severity int32, code, lifecycle, summary, resourceVersion string, observedAt time.Time, recoveredAt *time.Time, evidenceComplete, truncated, rbacWithheld bool, unknownReason string) issueFact {
	return issueFact{SourceType: source, SourceID: sourceID, ResourceUID: uid, APIGroup: apiGroup, Kind: kind, Namespace: namespace, Name: name, Category: category, Severity: severity, Code: code, LifecycleStatus: lifecycle, Summary: summary, ResourceVersion: resourceVersion, ObservedAt: observedAt, RecoveredAt: recoveredAt, EvidenceType: source, EvidenceSource: source, EvidenceRef: fmt.Sprintf("%s:%d", source, sourceID), EvidenceComplete: evidenceComplete, RBACWithheld: rbacWithheld, Truncated: truncated, UnknownReason: unknownReason}
}

// insightFingerprint 按集群、资源和规则生成稳定的异常标识。
func insightFingerprint(tenantID, projectID, clusterID int64, resourceUID, kind string, category int32, code string) string {
	value := fmt.Sprintf("%d\x00%d\x00%d\x00%s\x00%s\x00%d\x00%s", tenantID, projectID, clusterID, resourceUID, strings.ToLower(strings.TrimSpace(kind)), category, strings.ToLower(strings.TrimSpace(code)))
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

// latestIssueFacts 让每个指纹只参与一次状态转换，避免历史告警反复触发恢复或重新打开。
func latestIssueFacts(facts []issueFact, cluster clusterScope) []issueFact {
	positions := make(map[string]int, len(facts))
	latest := facts[:0]
	for _, fact := range facts {
		fact.Fingerprint = insightFingerprint(cluster.TenantID, cluster.ProjectID, cluster.ClusterID, fact.ResourceUID, fact.Kind, fact.Category, fact.Code)
		index, exists := positions[fact.Fingerprint]
		if !exists {
			positions[fact.Fingerprint] = len(latest)
			latest = append(latest, fact)
			continue
		}
		current := latest[index]
		if fact.ObservedAt.After(current.ObservedAt) || fact.ObservedAt.Equal(current.ObservedAt) && fact.SourceID > current.SourceID {
			latest[index] = fact
		}
	}
	return latest
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
