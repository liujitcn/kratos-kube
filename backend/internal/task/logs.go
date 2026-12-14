package task

import (
	"context"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kube-kit/logs"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ReadPodLog 读取已授权且仍属于同一 UID 的 Pod 当前或上一次容器日志快照。
func (s *MonitorTask) ReadPodLog(ctx context.Context, clusterID int64, namespace, name, uid, container string, previous bool) ([]string, string, string, bool, error) {
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	kube, _, err := s.liveReadClient(ctx, clusterID)
	if err != nil {
		return nil, "", "", false, err
	}
	var pod *v1.Pod
	pod, err = kube.Kubernetes.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, "", "", false, clusterReadError(err)
	}
	if string(pod.UID) != uid {
		return nil, "", "", false, errorsx.Conflict("资源索引已变化，请刷新后重试")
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
		return nil, "", "", false, errorsx.InvalidArgument("容器不存在")
	}
	var data []byte
	var truncated bool
	data, truncated, err = logs.Read(ctx, kube.Kubernetes, namespace, name, v1.PodLogOptions{Container: container, Previous: previous, TailLines: new(int64(200)), Timestamps: true}, 64*1024)
	if errors.IsBadRequest(err) {
		return nil, "", "", false, errorsx.InvalidArgument("集群拒绝读取，请检查容器和日志状态")
	}
	if err != nil {
		return nil, "", "", false, clusterReadError(err)
	}
	return containers, container, string(data), truncated, nil
}
