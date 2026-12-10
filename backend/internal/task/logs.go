package task

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/logs"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
)

// ReadPodLog 读取已授权且仍属于同一 UID 的 Pod 当前或上一次容器日志快照。
func (s *MonitorTask) ReadPodLog(ctx context.Context, clusterID int64, namespace, name, uid, container string, previous bool) ([]string, string, string, bool, error) {
	var cluster clusterRecord
	err := s.db.WithContext(ctx).Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND status=1 AND deleted_at=0", clusterID).Take(&cluster).Error
	if err != nil {
		return nil, "", "", false, err
	}
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var config *rest.Config
	config, err = s.connectionConfig(ctx, cluster)
	if err != nil {
		return nil, "", "", false, fmt.Errorf("集群连接配置不可用")
	}
	var kube *client.Client
	kube, err = client.New(config)
	if err != nil {
		return nil, "", "", false, fmt.Errorf("集群客户端不可用")
	}
	err = s.verifyClusterIdentity(ctx, cluster, kube)
	if err != nil {
		return nil, "", "", false, err
	}
	var pod *corev1.Pod
	pod, err = kube.Kubernetes.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil || string(pod.UID) != uid {
		return nil, "", "", false, fmt.Errorf("Pod 当前不可用")
	}
	containers := make([]string, 0, len(pod.Spec.Containers))
	for _, value := range pod.Spec.Containers {
		containers = append(containers, value.Name)
	}
	if len(containers) == 0 {
		return nil, "", "", false, nil
	}
	if container == "" {
		container = containers[0]
	}
	if !slices.Contains(containers, container) {
		return nil, "", "", false, fmt.Errorf("容器不存在")
	}
	var data []byte
	var truncated bool
	data, truncated, err = logs.Read(ctx, kube.Kubernetes, namespace, name, corev1.PodLogOptions{Container: container, Previous: previous, TailLines: new(int64(200)), Timestamps: true}, 64*1024)
	if err != nil {
		return nil, "", "", false, fmt.Errorf("日志读取失败")
	}
	return containers, container, string(data), truncated, nil
}
