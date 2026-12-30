package task

import (
	"context"

	"k8s.io/client-go/kubernetes"
)

// UpgradeTaskName 是任务管理中应用自动升级的调用目标。
const UpgradeTaskName = "manager.kube.Upgrade"

// UpgradeTask 表示处理一批到期升级实例的任务。
type UpgradeTask func(context.Context) ([]string, error)

// Exec 执行一轮升级检测，并返回任务日志所需的摘要和错误。
func (run UpgradeTask) Exec(ctx context.Context, _ map[string]string) ([]string, error) {
	return run(ctx)
}

// UpgradeClient 为已授权的升级和结果核对创建通过集群身份验证的客户端。
func (s *MonitorTask) UpgradeClient(ctx context.Context, clusterID int64) (kubernetes.Interface, error) {
	kube, _, err := s.liveReadClient(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	return kube.Kubernetes, nil
}
