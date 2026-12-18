package task

import (
	"context"
	"time"
)

// pruneHistory 按集群配置分批删除过期事件和资源变更，限制单次清理量。
func (s *MonitorTask) pruneHistory(ctx context.Context, cluster clusterRecord, now time.Time) error {
	issueRetentionDays := cluster.EventRetentionDays
	if issueRetentionDays <= 0 || (cluster.ChangeRetentionDays > 0 && cluster.ChangeRetentionDays < issueRetentionDays) {
		issueRetentionDays = cluster.ChangeRetentionDays
	}
	for _, policy := range []struct {
		table, column, scope string
		days                 int
	}{
		{"resource_event", "last_occurred_at", "tenant_id=? AND cluster_id=?", cluster.EventRetentionDays},
		{"resource_change", "observed_at", "tenant_id=? AND cluster_id=?", cluster.ChangeRetentionDays},
		{"traffic_edge_snapshot", "window_end", "tenant_id=? AND cluster_id=?", cluster.ChangeRetentionDays},
		{"vulnerability", "scanned_at", "tenant_id=? AND cluster_id=?", cluster.ChangeRetentionDays},
		{"delivery_drift", "last_observed_at", "tenant_id=? AND cluster_id=?", cluster.ChangeRetentionDays},
		{"issue_occurrence", "created_at", "issue_id IN (SELECT id FROM issue_info WHERE tenant_id=? AND cluster_id=?)", issueRetentionDays},
		{"issue_evidence", "observed_at", "issue_id IN (SELECT id FROM issue_info WHERE tenant_id=? AND cluster_id=?) AND id NOT IN (SELECT latest_evidence_id FROM issue_info WHERE tenant_id=? AND cluster_id=? AND latest_evidence_id>0)", issueRetentionDays},
		{"issue_ack", "ended_at", "issue_id IN (SELECT id FROM issue_info WHERE tenant_id=? AND cluster_id=?) AND ended_at IS NOT NULL", issueRetentionDays},
	} {
		if policy.days <= 0 {
			continue
		}
		cutoff := now.UTC().AddDate(0, 0, -policy.days)
		if cutoff.Year() < 1000 {
			continue
		}
		for range 10 {
			args := []any{cluster.TenantID, cluster.ID, cutoff}
			if policy.table == "issue_evidence" {
				args = []any{cluster.TenantID, cluster.ID, cluster.TenantID, cluster.ID, cutoff}
			}
			deleteSQL := "DELETE FROM " + policy.table + " WHERE " + policy.scope + " AND " + policy.column + " < ? LIMIT 1000"
			if s.db.Name() != "mysql" {
				deleteSQL = "DELETE FROM " + policy.table + " WHERE id IN (SELECT id FROM " + policy.table + " WHERE " + policy.scope + " AND " + policy.column + " < ? ORDER BY id LIMIT 1000)"
			}
			result := s.db.WithContext(ctx).Exec(deleteSQL, args...)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected < 1000 {
				break
			}
		}
	}
	return nil
}
