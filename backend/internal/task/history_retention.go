package task

import (
	"context"
	"time"
)

// pruneHistory 按集群配置分批删除过期事件和资源变更，限制单次清理量。
func (s *MonitorTask) pruneHistory(ctx context.Context, cluster clusterRecord, now time.Time) error {
	for _, policy := range []struct {
		table, column string
		days          int
	}{
		{"resource_event", "last_occurred_at", cluster.EventRetentionDays},
		{"resource_change", "observed_at", cluster.ChangeRetentionDays},
	} {
		if policy.days <= 0 {
			continue
		}
		cutoff := now.UTC().AddDate(0, 0, -policy.days)
		if cutoff.Year() < 1000 {
			continue
		}
		for range 10 {
			result := s.db.WithContext(ctx).Exec("DELETE FROM "+policy.table+" WHERE tenant_id=? AND cluster_id=? AND "+policy.column+" < ? LIMIT 1000", cluster.TenantID, cluster.ID, cutoff)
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
