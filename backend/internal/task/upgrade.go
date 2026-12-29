package task

import (
	"context"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v3/log"
	"k8s.io/client-go/kubernetes"
)

// UpgradeClient 为已授权的升级和结果核对创建通过集群身份验证的客户端。
func (s *MonitorTask) UpgradeClient(ctx context.Context, clusterID int64) (kubernetes.Interface, error) {
	kube, _, err := s.liveReadClient(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	return kube.Kubernetes, nil
}

// StartUpgradeLoop 独立轮询持久化升级计划，服务关闭时等待本轮退出，不依赖监控任务开关。
func StartUpgradeLoop(run func(context.Context) error) func() {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := run(ctx); err != nil && ctx.Err() == nil {
					log.Error("自动升级调度失败", "error", err)
				}
			}
		}
	})
	return func() { cancel(); wg.Wait() }
}
