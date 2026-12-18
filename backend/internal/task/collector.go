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
	"github.com/liujitcn/kratos-kube/backend/internal/stream"
)

const (
	// CollectorTaskName 是独立于轮询任务的长期资源采集任务名称。
	CollectorTaskName = "manager.kube.Collector"
	collectorLeaseTTL = 2 * time.Minute
)

// CollectorTask 持有集群资源 watch，并在租约有效期内持续维护资源投影。
type CollectorTask struct {
	monitor *MonitorTask
}

// NewCollectorTask 创建不带 SSE 通知的长期资源采集任务。
func NewCollectorTask(databases map[string]*gorm.Client) *CollectorTask {
	return &CollectorTask{monitor: NewMonitorTask(databases)}
}

// NewCollectorTaskWithSSE 创建带 SSE 刷新通知的长期资源采集任务。
func NewCollectorTaskWithSSE(databases map[string]*gorm.Client, runtime *sse.SSE) *CollectorTask {
	return NewCollectorTaskWithEventBus(databases, stream.NewInsightEventBus(runtime, nil))
}

// NewCollectorTaskWithEventBus 创建使用共享 集群洞察 事件总线的长期资源采集任务。
func NewCollectorTaskWithEventBus(databases map[string]*gorm.Client, eventBus *stream.InsightEventBus) *CollectorTask {
	return &CollectorTask{monitor: NewMonitorTaskWithEventBus(databases, eventBus)}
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
	slots := make(chan struct{}, 4)
	var workers sync.WaitGroup
	started := 0

schedule:
	for i := range clusters {
		select {
		case <-ctx.Done():
			break schedule
		case slots <- struct{}{}:
		}
		started++
		cluster := clusters[i]
		index := i
		workers.Go(func() {
			defer func() { <-slots }()
			runErr := s.runCluster(ctx, cluster)
			if runErr != nil {
				failures[index] = fmt.Errorf("集群 %d 长期采集失败: %w", cluster.ID, runErr)
				results[index] = fmt.Sprintf("集群 %d: 长期采集已停止", cluster.ID)
				return
			}
			results[index] = fmt.Sprintf("集群 %d: 长期采集已停止", cluster.ID)
		})
	}
	workers.Wait()
	return results[:started], errors.Join(append(failures, ctx.Err())...)
}

// runCluster 获取单集群采集租约，并在 watch 断线后重新建立初始快照。
func (s *CollectorTask) runCluster(ctx context.Context, cluster clusterRecord) error {
	monitor := s.monitor
	clusterScope := clusterScope{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ID}
	if monitor.collectorCheckpointRepo != nil {
		acquired, err := monitor.AcquireCollectorLease(ctx, clusterScope, monitor.instanceID, time.Now().Truncate(time.Millisecond), collectorLeaseTTL)
		if err != nil {
			return err
		}
		if !acquired {
			return nil
		}
		defer func() {
			_ = monitor.ReleaseCollectorLease(context.Background(), clusterScope, monitor.instanceID, time.Now().Truncate(time.Millisecond))
		}()
	}

	clusterContext, cancel := context.WithCancel(ctx)
	defer cancel()
	leaseErrors := make(chan error, 1)
	if monitor.collectorCheckpointRepo != nil {
		go s.renewClusterLease(clusterContext, clusterScope, monitor.instanceID, leaseErrors, cancel)
	}

	for clusterContext.Err() == nil {
		plan := resourceWatchPlan{}
		if monitor.collectorCheckpointRepo != nil {
			plan.owner = monitor.instanceID
		}
		collectContext, cancelCollect := context.WithTimeout(clusterContext, 60*time.Second)
		err := errors.Join(monitor.collect(collectContext, cluster, &plan), monitor.pruneHistory(collectContext, cluster, time.Now()))
		cancelCollect()
		if err != nil {
			if !waitCollectorRetry(clusterContext, 3*time.Second) {
				break
			}
			continue
		}
		if len(plan.collections) == 0 {
			if !waitCollectorRetry(clusterContext, 5*time.Second) {
				break
			}
			continue
		}
		err = monitor.watchCluster(clusterContext, cluster, plan)
		if clusterContext.Err() != nil {
			break
		}
		if err != nil && !waitCollectorRetry(clusterContext, time.Second) {
			break
		}
	}

	select {
	case err := <-leaseErrors:
		return err
	default:
		return nil
	}
}

// renewClusterLease 定期续租，并在租约丢失时停止当前集群的 watch。
func (s *CollectorTask) renewClusterLease(ctx context.Context, cluster clusterScope, owner string, errors chan<- error, cancel context.CancelFunc) {
	interval := collectorLeaseTTL / 3
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			ok, err := s.monitor.RenewCollectorLease(ctx, cluster, owner, now.Truncate(time.Millisecond), collectorLeaseTTL)
			if err != nil {
				errors <- err
				cancel()
				return
			}
			if !ok {
				errors <- fmt.Errorf("采集器租约已被其他实例接管")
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
