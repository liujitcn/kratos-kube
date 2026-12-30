package task

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kube-kit/inventory"
	"gorm.io/gen/field"
	"gorm.io/gorm/clause"
)

// SaveTrafficEdge 保存或更新一个服务流量边窗口，保证重复采集幂等。
func (s *MonitorTask) SaveTrafficEdge(ctx context.Context, row models.TrafficEdgeSnapshot) error {
	if s.trafficEdgeSnapshotRepo == nil {
		return fmt.Errorf("流量边仓储未初始化")
	}
	if row.ObservedAt.IsZero() {
		row.ObservedAt = time.Now().UTC()
	}
	if row.WindowStart.IsZero() {
		row.WindowStart = row.ObservedAt.Add(-5 * time.Minute)
	}
	if row.WindowEnd.IsZero() {
		row.WindowEnd = row.ObservedAt
	}
	if row.Fingerprint == "" {
		row.Fingerprint = optionalInsightFingerprint("traffic", fmt.Sprintf("%d\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s", row.ClusterID, row.WindowStart.UTC().Format(time.RFC3339Nano), row.WindowEnd.UTC().Format(time.RFC3339Nano), row.Source, row.FromUID, row.ToUID, row.SourceRef))
	}
	return s.trafficEdgeSnapshotRepo.Query(ctx).TrafficEdgeSnapshot.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "fingerprint"}}, DoUpdates: clause.AssignmentColumns([]string{"request_count", "error_count", "error_rate", "latency_p50_ms", "latency_p95_ms", "latency_p99_ms", "freshness", "status", "coverage_complete", "rbac_withheld", "summary", "observed_at", "updated_at"})}).Create(&row)
}

// SaveVulnerability 保存或更新一个漏洞结果，保证重复扫描幂等。
func (s *MonitorTask) SaveVulnerability(ctx context.Context, row models.Vulnerability) error {
	if s.vulnerabilityRepo == nil {
		return fmt.Errorf("漏洞仓储未初始化")
	}
	if row.ScannedAt.IsZero() {
		row.ScannedAt = time.Now().UTC()
	}
	if row.Fingerprint == "" {
		row.Fingerprint = optionalInsightFingerprint("vulnerability", fmt.Sprintf("%d\x00%s\x00%s\x00%s\x00%s", row.ClusterID, row.ResourceUID, row.VulnerabilityID, row.PackageName, row.Image))
	}
	return s.vulnerabilityRepo.Query(ctx).Vulnerability.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "fingerprint"}}, DoUpdates: clause.AssignmentColumns([]string{"severity", "installed_version", "fixed_version", "scanner", "scanner_version", "scanned_at", "freshness", "status", "coverage_complete", "rbac_withheld", "summary", "updated_at"})}).Create(&row)
}

// SaveDeliveryDrift 保存一个交付漂移时间线快照，保证同一观测版本重复写入幂等。
func (s *MonitorTask) SaveDeliveryDrift(ctx context.Context, row models.DeliveryDrift) error {
	if s.deliveryDriftRepo == nil || s.tx == nil {
		return fmt.Errorf("交付漂移仓储未初始化")
	}
	if row.LastObservedAt.IsZero() {
		row.LastObservedAt = time.Now().UTC()
	}
	if row.FirstDetectedAt.IsZero() {
		row.FirstDetectedAt = row.LastObservedAt
	}
	if row.DriftStatus == "synced" && row.ResolvedAt == nil {
		resolvedAt := row.LastObservedAt
		row.ResolvedAt = &resolvedAt
	}
	if row.Fingerprint == "" {
		row.Fingerprint = optionalInsightFingerprint("drift", fmt.Sprintf("%d\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s", row.ClusterID, row.ResourceUID, row.SourceType, row.SourceRef, row.ExpectedVersion, row.ObservedVersion, row.DriftStatus))
	}
	return s.tx.Transaction(ctx, func(txCtx context.Context) error {
		_, err := s.deliveryDriftRepo.Query(txCtx).DeliveryDrift.WithContext(txCtx).Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND resource_uid=? AND source_type=? AND resolved_at IS NULL AND fingerprint<>?", row.TenantID, row.ProjectID, row.ClusterID, row.ResourceUID, row.SourceType, row.Fingerprint)).Updates(map[string]any{"resolved_at": row.LastObservedAt, "updated_at": row.LastObservedAt})
		if err != nil {
			return err
		}
		return s.deliveryDriftRepo.Query(txCtx).DeliveryDrift.WithContext(txCtx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "fingerprint"}}, DoUpdates: clause.AssignmentColumns([]string{"source_revision", "expected_version", "observed_version", "drift_status", "last_observed_at", "resolved_at", "freshness", "coverage_complete", "rbac_withheld", "evidence_ref", "summary", "updated_at"})}).Create(&row)
	})
}

// reconcileWatchProjection 在单资源 watch 提交后刷新 Issue，并按需刷新基础拓扑。
func (s *MonitorTask) reconcileWatchProjection(ctx context.Context, cluster clusterRecord, selection inventory.Resource, now time.Time) error {
	projectionLock := s.watchProjectionLock(cluster.ID)
	projectionLock.Lock()
	defer projectionLock.Unlock()

	clusterScope := clusterScope{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ID}
	complete := true
	var err error
	if s.collectorCheckpointRepo != nil {
		complete, err = s.collectorCoverageComplete(ctx, clusterScope)
		if err != nil {
			return err
		}
	}
	if s.issueInfoRepo != nil {
		err = s.ReconcileCluster(ctx, clusterScope, complete, now)
	}
	if s.resourceEdgeRepo != nil && topologyResourceKind(selection.Kind) {
		err = errors.Join(err, s.ReconcileResourceEdges(ctx, clusterScope, now))
	}
	if s.vulnerabilityRepo != nil && s.deliveryDriftRepo != nil && s.resourceInfoRepo != nil && optionalInsightResourceGroup(selection.GVR.Group) {
		err = errors.Join(err, s.ReconcileOptionalInsights(ctx, clusterScope, now))
	}
	return err
}

// watchProjectionLock 返回单集群 watch 投影锁，避免同一集群的资源集合并发重算互相覆盖。
func (s *MonitorTask) watchProjectionLock(clusterID int64) *sync.Mutex {
	s.projectionLocksMu.Lock()
	defer s.projectionLocksMu.Unlock()
	if s.projectionLocks == nil {
		s.projectionLocks = make(map[int64]*sync.Mutex)
	}
	lock := s.projectionLocks[clusterID]
	if lock == nil {
		lock = new(sync.Mutex)
		s.projectionLocks[clusterID] = lock
	}
	return lock
}

// ReconcileOptionalInsights 从资源摘要投影漏洞和 Helm/GitOps 漂移结果。
func (s *MonitorTask) ReconcileOptionalInsights(ctx context.Context, cluster clusterScope, now time.Time) error {
	if s.vulnerabilityRepo == nil || s.deliveryDriftRepo == nil || s.resourceInfoRepo == nil {
		return fmt.Errorf("可选洞察仓储未初始化")
	}
	staleAt := now.Add(-15 * time.Minute)
	_, err := s.vulnerabilityRepo.Query(ctx).Vulnerability.WithContext(ctx).Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND status=? AND scanned_at<?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, "open", staleAt)).Updates(map[string]any{"freshness": "stale", "coverage_complete": false, "updated_at": now})
	if err != nil {
		return err
	}
	_, err = s.deliveryDriftRepo.Query(ctx).DeliveryDrift.WithContext(ctx).Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND resolved_at IS NULL AND last_observed_at<?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, staleAt)).Updates(map[string]any{"freshness": "stale", "coverage_complete": false, "updated_at": now})
	if err != nil {
		return err
	}
	var resources []resourceInsightRow
	resourceInfo := s.resourceInfoRepo.Query(ctx).ResourceInfo
	// 资源索引按租户和集群隔离，投影结果的项目归属由集群提供。
	err = resourceInfo.WithContext(ctx).Unscoped().
		Select(resourceInfo.UID, resourceInfo.APIGroup, resourceInfo.Kind, resourceInfo.Namespace, resourceInfo.Name, resourceInfo.Summary, resourceInfo.ObservedAt).
		Where(resourceInfo.TenantID.Eq(cluster.TenantID), resourceInfo.ClusterID.Eq(cluster.ClusterID), resourceInfo.RemovedAt.IsNull(),
			resourceInfo.APIGroup.In("aquasecurity.github.io", "argoproj.io", "kustomize.toolkit.fluxcd.io", "helm.toolkit.fluxcd.io", "helm.storage")).
		Scan(&resources)
	if err != nil {
		return err
	}
	for _, resource := range resources {
		var fields map[string]any
		if json.Unmarshal([]byte(resource.Summary), &fields) != nil {
			continue
		}
		if resource.APIGroup == "aquasecurity.github.io" {
			err = s.saveVulnerabilityItems(ctx, cluster, resource, fields, now)
			if err != nil {
				return err
			}
		}
		if resource.APIGroup == "argoproj.io" || resource.APIGroup == "kustomize.toolkit.fluxcd.io" || resource.APIGroup == "helm.toolkit.fluxcd.io" || resource.APIGroup == "helm.storage" {
			err = s.saveDeliveryDriftProjection(ctx, cluster, resource, fields, now)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

type resourceInsightRow struct {
	ResourceUID string    `gorm:"column:uid"`
	APIGroup    string    `gorm:"column:api_group"`
	Kind        string    `gorm:"column:kind"`
	Namespace   string    `gorm:"column:namespace"`
	Name        string    `gorm:"column:name"`
	Summary     string    `gorm:"column:summary"`
	ObservedAt  time.Time `gorm:"column:observed_at"`
}

// saveVulnerabilityItems 保存资源摘要中的脱敏漏洞条目。
func (s *MonitorTask) saveVulnerabilityItems(ctx context.Context, cluster clusterScope, resource resourceInsightRow, fields map[string]any, now time.Time) error {
	items, ok := fields["vulnerability_items"].([]any)
	if !ok {
		return nil
	}
	image := stringValue(fields["vulnerability_image"])
	scanner := stringValue(fields["vulnerability_scanner"])
	scannerVersion := stringValue(fields["vulnerability_scanner_version"])
	scannedAt := resource.ObservedAt
	if scannedAt.IsZero() {
		scannedAt = now
	}
	freshness := "fresh"
	if now.Sub(scannedAt) > 15*time.Minute {
		freshness = "stale"
	}
	seen := make(map[string]struct{}, len(items))
	validItems := 0
	for _, item := range items {
		value, ok := item.(map[string]any)
		if !ok {
			continue
		}
		row := models.Vulnerability{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ClusterID, ResourceUID: resource.ResourceUID, APIGroup: resource.APIGroup, Kind: resource.Kind, Namespace: resource.Namespace, Name: resource.Name, Image: image, VulnerabilityID: stringValue(value["vulnerability_id"]), Severity: stringValue(value["severity"]), PackageName: stringValue(value["package_name"]), InstalledVersion: stringValue(value["installed_version"]), FixedVersion: stringValue(value["fixed_version"]), Scanner: scanner, ScannerVersion: scannerVersion, ScannedAt: scannedAt, Freshness: freshness, Status: "open", CoverageComplete: true, Summary: fmt.Sprintf("%s:%s", stringValue(value["vulnerability_id"]), stringValue(value["severity"]))}
		if row.VulnerabilityID == "" {
			continue
		}
		row.Fingerprint = optionalInsightFingerprint("vulnerability", fmt.Sprintf("%d\x00%s\x00%s\x00%s\x00%s", row.ClusterID, row.ResourceUID, row.VulnerabilityID, row.PackageName, row.Image))
		seen[row.Fingerprint] = struct{}{}
		validItems++
		if err := s.SaveVulnerability(ctx, row); err != nil {
			return err
		}
	}
	if len(items) == 0 || validItems > 0 {
		query := s.vulnerabilityRepo.Query(ctx).Vulnerability.WithContext(ctx).Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND resource_uid=? AND status=?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, resource.ResourceUID, "open"))
		if len(seen) > 0 {
			fingerprints := make([]string, 0, len(seen))
			for fingerprint := range seen {
				fingerprints = append(fingerprints, fingerprint)
			}
			query = query.Where(field.NewUnsafeFieldRaw("fingerprint NOT IN ?", fingerprints))
		}
		_, err := query.Updates(map[string]any{"status": "resolved", "freshness": freshness, "scanned_at": scannedAt, "coverage_complete": true, "updated_at": now})
		return err
	}
	return nil
}

// saveDeliveryDriftProjection 保存资源摘要中的交付漂移结果。
func (s *MonitorTask) saveDeliveryDriftProjection(ctx context.Context, cluster clusterScope, resource resourceInsightRow, fields map[string]any, now time.Time) error {
	sourceType := stringValue(fields["delivery_source_type"])
	status := stringValue(fields["delivery_drift_status"])
	if sourceType == "" || status == "" {
		return nil
	}
	observedAt := resource.ObservedAt
	if observedAt.IsZero() {
		observedAt = now
	}
	freshness := "fresh"
	if now.Sub(observedAt) > 15*time.Minute {
		freshness = "stale"
	}
	var resolvedAt *time.Time
	if status == "synced" {
		resolvedAt = &observedAt
	}
	row := models.DeliveryDrift{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ClusterID, ResourceUID: resource.ResourceUID, APIGroup: resource.APIGroup, Kind: resource.Kind, Namespace: resource.Namespace, Name: resource.Name, SourceType: sourceType, SourceRef: stringValue(fields["delivery_source_ref"]), SourceRevision: stringValue(fields["delivery_source_revision"]), ExpectedVersion: stringValue(fields["delivery_expected_version"]), ObservedVersion: stringValue(fields["delivery_observed_version"]), DriftStatus: status, FirstDetectedAt: observedAt, LastObservedAt: observedAt, ResolvedAt: resolvedAt, Freshness: freshness, CoverageComplete: status != "unknown", EvidenceRef: fmt.Sprintf("resource:%s", resource.ResourceUID), Summary: fmt.Sprintf("%s=%s", stringValue(fields["delivery_expected_version"]), stringValue(fields["delivery_observed_version"]))}
	return s.SaveDeliveryDrift(ctx, row)
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func optionalInsightFingerprint(kind, value string) string {
	digest := sha256.Sum256([]byte(kind + "\x00" + value))
	return hex.EncodeToString(digest[:])
}

// topologyResourceKind 判断资源变化是否可能影响当前基础拓扑关系。
func topologyResourceKind(kind string) bool {
	switch kind {
	case "Pod", "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "Job", "CronJob", "Service", "Ingress", "Gateway", "EndpointSlice":
		return true
	default:
		return false
	}
}

// optionalInsightResourceGroup 判断资源变化是否可能影响漏洞或交付漂移洞察。
func optionalInsightResourceGroup(group string) bool {
	switch group {
	case "aquasecurity.github.io", "argoproj.io", "kustomize.toolkit.fluxcd.io", "helm.toolkit.fluxcd.io", "helm.storage":
		return true
	default:
		return false
	}
}
