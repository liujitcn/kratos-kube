package task

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data"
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
	var err error
	err = s.tx.Transaction(ctx, func(txCtx context.Context) error {
		err = s.lockProjectionCluster(txCtx, cluster)
		if err != nil {
			return err
		}
		q := s.collectorCheckpointRepo.Query(txCtx).CollectorCheckpoint
		var current *models.CollectorCheckpoint
		current, err = q.WithContext(txCtx).Where(q.TenantID.Eq(cluster.TenantID), q.ProjectID.Eq(cluster.ProjectID), q.ClusterID.Eq(cluster.ClusterID), q.Kind.Eq("__cluster__")).Clauses(clause.Locking{Strength: "UPDATE"}).Take()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			checkpoint := models.CollectorCheckpoint{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ClusterID, Kind: "__cluster__", OwnerID: owner, LeaseUntil: lease, Status: "leased", CreatedAt: now, UpdatedAt: now}
			err = q.WithContext(txCtx).Create(&checkpoint)
		} else if err == nil {
			if current.OwnerID != "" && current.OwnerID != owner && current.LeaseUntil.After(now) {
				return nil
			}
			_, err = q.WithContext(txCtx).Where(q.ID.Eq(current.ID)).Updates(values)
		}
		acquired = err == nil
		return err
	})
	return acquired && err == nil, err
}

// lockProjectionCluster 先锁集群行，串行化同一集群的租约、检查点和投影重算。
func (s *MonitorTask) lockProjectionCluster(ctx context.Context, cluster clusterScope) error {
	q := s.clusterInfoRepo.Query(ctx).ClusterInfo
	_, err := q.WithContext(ctx).Select(q.ID).Where(q.ID.Eq(cluster.ClusterID), q.TenantID.Eq(cluster.TenantID), q.ProjectID.Eq(cluster.ProjectID), q.Status.Eq(1)).Clauses(clause.Locking{Strength: "UPDATE"}).Take()
	return err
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
	if s.collectorCheckpointRepo == nil || s.db == nil {
		return errors.New("采集 checkpoint 未初始化")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current models.ClusterInfo
		err := tx.Select("id").Where("id=? AND tenant_id=? AND project_id=? AND status=1", cluster.ClusterID, cluster.TenantID, cluster.ProjectID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&current).Error
		if err != nil {
			return err
		}
		_, err = saveLockedCheckpoint(tx, cluster, apiGroup, apiVersion, kind, namespace, resourceVersion, owner, status, message, observedAt, resync)
		return err
	})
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

// lockCollectionCluster 在写入前锁定集群，确保本次观测的连接配置和项目仍然有效。
func lockCollectionCluster(tx *gorm.DB, cluster clusterRecord) error {
	var current clusterRecord
	err := tx.Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND tenant_id=? AND project_id=? AND status=1 AND deleted_at=0", cluster.ID, cluster.TenantID, cluster.ProjectID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&current).Error
	if err != nil {
		return err
	}
	if current.CredentialID != cluster.CredentialID || current.AuthType != cluster.AuthType || current.ContextName != cluster.ContextName || current.APIServer != cluster.APIServer {
		return fmt.Errorf("集群连接配置已更新")
	}
	return nil
}

// saveLockedCheckpoint 在集群行锁保护下校验租约，返回是否允许当前事务继续写入资源投影。
func saveLockedCheckpoint(tx *gorm.DB, cluster clusterScope, apiGroup, apiVersion, kind, namespace, version, owner, status, message string, now time.Time, resync bool) (bool, error) {
	const scope = "tenant_id=? AND project_id=? AND cluster_id=?"
	var lease models.CollectorCheckpoint
	err := tx.Where(scope+" AND kind=?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID, "__cluster__").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&lease).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, err
	}
	active := lease.OwnerID != "" && lease.LeaseUntil.After(time.Now())
	if owner != "" && (!active || lease.OwnerID != owner) {
		return false, errors.New("采集器租约已失效")
	}
	// Helm 仅由全量轮询维护，不参与增量监听覆盖状态。
	if apiGroup == "helm.storage" {
		return true, nil
	}
	if owner == "" && active {
		return false, nil
	}
	const condition = scope + " AND api_group=? AND api_version=? AND kind=? AND namespace=?"
	args := []any{cluster.TenantID, cluster.ProjectID, cluster.ClusterID, apiGroup, apiVersion, kind, namespace}
	var current models.CollectorCheckpoint
	err = tx.Where(condition, args...).Order("id DESC").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&current).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		checkpoint := models.CollectorCheckpoint{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ClusterID, APIGroup: apiGroup, APIVersion: apiVersion, Kind: kind, Namespace: namespace, ResourceVersion: version, OwnerID: owner, LeaseUntil: now, LastEventAt: &now, Status: status, ErrorMessage: message, CreatedAt: now, UpdatedAt: now}
		if resync {
			checkpoint.LastResyncAt = &now
			checkpoint.ResyncCount = 1
		}
		return true, tx.Create(&checkpoint).Error
	}
	if err != nil {
		return false, err
	}
	if owner == "" && current.LastEventAt != nil && current.LastEventAt.After(now) {
		return false, nil
	}
	values := map[string]any{"resource_version": version, "owner_id": owner, "last_event_at": now, "updated_at": now, "status": status, "error_message": message}
	if resync {
		values["last_resync_at"] = now
		values["resync_count"] = current.ResyncCount + 1
	}
	// 旧库可能只有普通索引，同一范围的历史重复记录同时推进。
	return true, tx.Model(&models.CollectorCheckpoint{}).Where(condition, args...).Updates(values).Error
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
