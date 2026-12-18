package task

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kube-kit/inventory"
	"gorm.io/gen/field"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type clusterScope struct {
	TenantID  int64
	ProjectID int64
	ClusterID int64
}

// AcquireCollectorLease 尝试获得一个集群的短期采集租约。
func (s *MonitorTask) AcquireCollectorLease(ctx context.Context, cluster clusterScope, owner string, now time.Time, ttl time.Duration) (bool, error) {
	if s.collectorCheckpointRepo == nil || s.tx == nil {
		return false, errors.New("采集 checkpoint 未初始化")
	}
	if owner == "" {
		return false, errors.New("采集器租约所有者不能为空")
	}
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	lease := now.Add(ttl)
	values := map[string]any{"owner_id": owner, "lease_until": lease, "status": "leased", "error_message": "", "updated_at": now}
	acquired := false
	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		query := s.collectorCheckpointRepo.Query(txCtx).CollectorCheckpoint.WithContext(txCtx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND kind=?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, "__cluster__")).Clauses(clause.Locking{Strength: "UPDATE"})
		current, queryErr := query.Take()
		if queryErr == nil {
			if current.OwnerID != "" && current.OwnerID != owner && current.LeaseUntil.After(now) {
				return nil
			}
			result, updateErr := query.Updates(values)
			acquired = result.RowsAffected > 0
			return updateErr
		}
		if !errors.Is(queryErr, gorm.ErrRecordNotFound) {
			return queryErr
		}
		result, updateErr := query.Where(field.NewUnsafeFieldRaw("owner_id=? OR owner_id='' OR lease_until<=?", owner, now)).Updates(values)
		if updateErr != nil {
			return updateErr
		}
		if result.RowsAffected > 0 {
			acquired = true
			return nil
		}
		checkpoint := models.CollectorCheckpoint{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ClusterID, Kind: "__cluster__", OwnerID: owner, LeaseUntil: lease, Status: "leased", ErrorMessage: "", CreatedAt: now, UpdatedAt: now}
		updateErr = query.Clauses(clause.OnConflict{DoNothing: true}).Create(&checkpoint)
		if updateErr != nil {
			return updateErr
		}
		current, updateErr = query.Take()
		if updateErr != nil {
			return updateErr
		}
		if current.OwnerID == owner {
			acquired = true
			return nil
		}
		result, updateErr = query.Where(field.NewUnsafeFieldRaw("owner_id=? OR owner_id='' OR lease_until<=?", owner, now)).Updates(values)
		acquired = result.RowsAffected > 0
		return updateErr
	})
	return acquired, err
}

// RenewCollectorLease 延长当前采集器持有的集群租约。
func (s *MonitorTask) RenewCollectorLease(ctx context.Context, cluster clusterScope, owner string, now time.Time, ttl time.Duration) (bool, error) {
	if s.collectorCheckpointRepo == nil {
		return false, errors.New("采集 checkpoint 未初始化")
	}
	if owner == "" {
		return false, errors.New("采集器租约所有者不能为空")
	}
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	result, err := s.collectorCheckpointRepo.Query(ctx).CollectorCheckpoint.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND kind=? AND owner_id=? AND lease_until>?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, "__cluster__", owner, now)).Updates(map[string]any{"lease_until": now.Add(ttl), "status": "leased", "error_message": "", "updated_at": now})
	return result.RowsAffected > 0, err
}

// ReleaseCollectorLease 释放当前采集器持有的集群租约。
func (s *MonitorTask) ReleaseCollectorLease(ctx context.Context, cluster clusterScope, owner string, now time.Time) error {
	if s.collectorCheckpointRepo == nil {
		return errors.New("采集 checkpoint 未初始化")
	}
	_, err := s.collectorCheckpointRepo.Query(ctx).CollectorCheckpoint.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND kind=? AND owner_id=?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, "__cluster__", owner)).Updates(map[string]any{"owner_id": "", "lease_until": now, "status": "ready"})
	return err
}

// SaveCheckpoint 保存资源范围的 resourceVersion 和采集状态。
func (s *MonitorTask) SaveCheckpoint(ctx context.Context, cluster clusterScope, apiGroup, apiVersion, kind, namespace, resourceVersion, owner, status, message string, observedAt time.Time, resync bool) error {
	if s.collectorCheckpointRepo == nil || s.tx == nil {
		return errors.New("采集 checkpoint 未初始化")
	}
	values := map[string]any{"tenant_id": cluster.TenantID, "project_id": cluster.ProjectID, "cluster_id": cluster.ClusterID, "api_group": apiGroup, "api_version": apiVersion, "kind": kind, "namespace": namespace, "resource_version": resourceVersion, "owner_id": owner, "last_event_at": observedAt, "status": status, "error_message": message}
	checkpoint := models.CollectorCheckpoint{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ClusterID, APIGroup: apiGroup, APIVersion: apiVersion, Kind: kind, Namespace: namespace, ResourceVersion: resourceVersion, OwnerID: owner, LeaseUntil: observedAt, LastEventAt: &observedAt, Status: status, ErrorMessage: message, CreatedAt: observedAt, UpdatedAt: observedAt}
	if resync {
		values["last_resync_at"] = observedAt
		values["resync_count"] = gorm.Expr("resync_count + 1")
		checkpoint.LastResyncAt = &observedAt
		checkpoint.ResyncCount = 1
	}
	return s.tx.Transaction(ctx, func(txCtx context.Context) error {
		lease, err := s.collectorCheckpointRepo.Query(txCtx).CollectorCheckpoint.WithContext(txCtx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND kind=?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, "__cluster__")).Clauses(clause.Locking{Strength: "UPDATE"}).Take()
		if err == nil {
			active := lease.OwnerID != "" && lease.LeaseUntil.After(observedAt)
			if active && owner == "" {
				return nil
			}
			if owner != "" && (!active || lease.OwnerID != owner) {
				return fmt.Errorf("采集器租约已失效")
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		} else if owner != "" {
			return fmt.Errorf("采集器租约已失效")
		}
		return s.collectorCheckpointRepo.Query(txCtx).CollectorCheckpoint.WithContext(txCtx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "tenant_id"}, {Name: "project_id"}, {Name: "cluster_id"}, {Name: "api_group"}, {Name: "api_version"}, {Name: "kind"}, {Name: "namespace"}}, DoUpdates: clause.Assignments(values)}).Create(&checkpoint)
	})
}

// assertCollectorLease 在投影写入事务中校验采集器仍持有当前集群租约。
func (s *MonitorTask) assertCollectorLease(tx *gorm.DB, cluster clusterScope, owner string, now time.Time) error {
	if owner == "" {
		return nil
	}
	var lease models.CollectorCheckpoint
	err := tx.Where("tenant_id=? AND project_id=? AND cluster_id=? AND kind=?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, "__cluster__").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&lease).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && (lease.OwnerID != owner || !lease.LeaseUntil.After(now))) {
		return fmt.Errorf("采集器租约已失效")
	}
	return err
}

// collectorCoverageComplete 判断一个集群的资源范围 checkpoint 是否全部可用于恢复投影。
func (s *MonitorTask) collectorCoverageComplete(ctx context.Context, cluster clusterScope) (bool, error) {
	if s.collectorCheckpointRepo == nil {
		return false, errors.New("采集 checkpoint 未初始化")
	}
	var checkpoints []struct {
		Status          string
		ResourceVersion string
	}
	query := s.collectorCheckpointRepo.Query(ctx).CollectorCheckpoint.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND kind <> ?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, "__cluster__"))
	err := query.Select(field.NewUnsafeFieldRaw("status,resource_version")).Scan(&checkpoints)
	if err != nil {
		return false, err
	}
	if len(checkpoints) == 0 {
		return false, nil
	}
	for _, checkpoint := range checkpoints {
		if (checkpoint.Status != "ready" && checkpoint.Status != "deleted") || checkpoint.ResourceVersion == "" {
			return false, nil
		}
	}
	return true, nil
}

// collectionCheckpointStatus 将单个资源范围的读取结果映射为可持久化的 checkpoint 状态。
func collectionCheckpointStatus(collection inventory.Collection) (string, string) {
	if collection.Err == nil {
		return "ready", ""
	}
	message := collection.Reason()
	if message == "Forbidden" || message == "Unauthorized" {
		return "permission_denied", message
	}
	if message == "Expired" {
		return "resync_required", message
	}
	return "interrupted", message
}
