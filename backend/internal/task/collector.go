package task

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/liujitcn/kratos-core/sse"
	"github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kratos-kube/backend/internal/stream"
	dbgorm "gorm.io/gorm"
)

const (
	// CollectorTaskName 是独立于轮询任务的长期资源采集任务名称。
	CollectorTaskName = "manager.kube.Collector"
	collectorLeaseTTL = 2 * time.Minute
)

// CollectorTask 持有集群资源 watch，并在租约有效期内持续维护资源投影。
type CollectorTask struct {
	monitor *MonitorTask
	active  sync.Map
	slots   chan struct{}
}

// NewCollectorTask 创建不带 SSE 通知的长期资源采集任务。
func NewCollectorTask(databases map[string]*gorm.Client) *CollectorTask {
	return NewCollectorTaskWithEventBus(databases, nil)
}

// NewCollectorTaskWithSSE 创建带 SSE 刷新通知的长期资源采集任务。
func NewCollectorTaskWithSSE(databases map[string]*gorm.Client, runtime *sse.SSE) *CollectorTask {
	return NewCollectorTaskWithEventBus(databases, stream.NewInsightEventBus(runtime, nil))
}

// NewCollectorTaskWithEventBus 创建使用共享 集群洞察 事件总线的长期资源采集任务。
func NewCollectorTaskWithEventBus(databases map[string]*gorm.Client, eventBus *stream.InsightEventBus) *CollectorTask {
	return &CollectorTask{monitor: NewMonitorTaskWithEventBus(databases, eventBus), slots: make(chan struct{}, 4)}
}

// Exec 为每个已启用集群启动一个带租约续期的长期采集循环。
func (s *CollectorTask) Exec(ctx context.Context, args map[string]string) ([]string, error) {
	if s == nil || s.monitor == nil {
		return nil, errors.New("collector task 未初始化")
	}
	if strings.EqualFold(args["enabled"], "false") {
		return []string{"集群洞察 实时采集已关闭，保留轮询采集"}, nil
	}
	clusters, err := s.monitor.loadActiveClusters(ctx)
	if err != nil {
		return nil, err
	}
	results := make([]string, len(clusters))
	failures := make([]error, len(clusters))
	// 并发限制只约束全量采集，长期 watch 不占用后续集群的名额。
	var workers sync.WaitGroup
	for i, cluster := range clusters {
		// 定时任务重入时只接管新增集群，不能复用本实例的有效租约重复监听。
		if _, running := s.active.LoadOrStore(cluster.ID, struct{}{}); running {
			results[i] = fmt.Sprintf("集群 %d: 正在采集", cluster.ID)
			continue
		}
		workers.Go(func() {
			defer s.active.Delete(cluster.ID)
			failures[i] = s.runCluster(ctx, cluster)
			if failures[i] != nil {
				failures[i] = fmt.Errorf("集群 %d 长期采集失败: %w", cluster.ID, collectionFailure(failures[i]))
			}
			results[i] = fmt.Sprintf("集群 %d: 长期采集已停止", cluster.ID)
		})
	}
	workers.Wait()
	return results, errors.Join(append(failures, ctx.Err())...)
}

// runCluster 获取单集群采集租约，并在 watch 断线后重新建立初始快照。
func (s *CollectorTask) runCluster(ctx context.Context, cluster clusterRecord) (err error) {
	monitor := s.monitor
	clusterScope := clusterScope{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ID}
	if monitor.collectorCheckpointRepo != nil {
		var acquired bool
		acquired, err = monitor.AcquireCollectorLease(ctx, clusterScope, monitor.instanceID, time.Now().Truncate(time.Millisecond), collectorLeaseTTL)
		if err != nil {
			return err
		}
		if !acquired {
			return nil
		}
		defer func() {
			releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			err = errors.Join(err, monitor.ReleaseCollectorLease(releaseCtx, clusterScope, monitor.instanceID, time.Now().Truncate(time.Millisecond)))
		}()
	}

	clusterContext, cancel := context.WithCancel(ctx)
	var renewal sync.WaitGroup
	defer renewal.Wait()
	defer cancel()
	leaseErrors := make(chan error, 1)
	if monitor.collectorCheckpointRepo != nil {
		renewal.Go(func() {
			s.renewClusterLease(clusterContext, clusterScope, cluster, monitor.instanceID, leaseErrors, cancel)
		})
	}

collect:
	for clusterContext.Err() == nil {
		plan := resourceWatchPlan{}
		if monitor.collectorCheckpointRepo != nil {
			plan.owner = monitor.instanceID
		}
		select {
		case <-clusterContext.Done():
			break collect
		case s.slots <- struct{}{}:
			collectContext, cancelCollect := context.WithTimeout(clusterContext, 60*time.Second)
			err = errors.Join(monitor.collect(collectContext, cluster, &plan), monitor.pruneHistory(collectContext, cluster, time.Now()))
			cancelCollect()
			<-s.slots
		}
		if len(plan.collections) == 0 {
			if !waitCollectorRetry(clusterContext, 5*time.Second) {
				break
			}
			continue
		}
		if err != nil {
			// 可选资源无权限时仍应监听已成功提交的范围，并周期性重试缺失范围。
			partial, stop := context.WithTimeout(clusterContext, time.Minute)
			err = monitor.watchCluster(partial, cluster, plan)
			stop()
		} else {
			err = monitor.watchCluster(clusterContext, cluster, plan)
		}
		if clusterContext.Err() != nil {
			break
		}
		if err != nil && !waitCollectorRetry(clusterContext, time.Second) {
			break
		}
	}

	select {
	case err = <-leaseErrors:
		return err
	default:
		return nil
	}
}

// renewClusterLease 定期续租，并在租约丢失时停止当前集群的 watch。
func (s *CollectorTask) renewClusterLease(ctx context.Context, cluster clusterScope, initial clusterRecord, owner string, failures chan<- error, cancel context.CancelFunc) {
	interval := collectorLeaseTTL / 3
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			var current clusterRecord
			err := s.monitor.db.WithContext(ctx).Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).
				Where("id=? AND tenant_id=? AND project_id=? AND status=1 AND deleted_at=0", cluster.ClusterID, cluster.TenantID, cluster.ProjectID).Take(&current).Error
			if err != nil || current.CredentialID != initial.CredentialID || current.AuthType != initial.AuthType || current.ContextName != initial.ContextName || current.APIServer != initial.APIServer || current.EventRetentionDays != initial.EventRetentionDays || current.ChangeRetentionDays != initial.ChangeRetentionDays {
				if err != nil && !errors.Is(err, dbgorm.ErrRecordNotFound) && ctx.Err() == nil {
					failures <- err
				}
				cancel()
				return
			}
			var ok bool
			ok, err = s.monitor.RenewCollectorLease(ctx, cluster, owner, now.Truncate(time.Millisecond), collectorLeaseTTL)
			if err != nil {
				failures <- err
				cancel()
				return
			}
			if !ok {
				failures <- fmt.Errorf("采集器租约已被其他实例接管")
				cancel()
				return
			}
		}
	}
}

// waitCollectorRetry 等待 watch 重建前的退避时间。
func waitCollectorRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
