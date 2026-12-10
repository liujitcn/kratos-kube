package task

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/liujitcn/kube-kit/metrics"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestMonitorConnectionConfig 验证仅接受静态、可信证书的集群连接配置。
func TestMonitorConnectionConfig(t *testing.T) {
	base := `apiVersion: v1
kind: Config
current-context: test
clusters:
- name: test
  cluster:
    server: https://cluster.example.test
contexts:
- name: test
  context:
    cluster: test
    user: test
users:
- name: test
  user:
`
	for _, tc := range []struct {
		name, credential string
		valid            bool
	}{
		{"static", "    token: test-token\n", true},
		{"exec", "    exec:\n      command: example\n      apiVersion: client.authentication.k8s.io/v1\n      interactiveMode: Never\n", false},
		{"tokenFile", "    tokenFile: /tmp/credential\n", false},
		{"impersonation", "    token: test-token\n    as: another-user\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := KubeconfigConnection([]byte(base+tc.credential), "test")
			if (err == nil) != tc.valid {
				t.Fatalf("集群连接配置验证结果不符，err=%v", err)
			}
		})
	}
}

// TestResourceSummary 验证观测摘要不包含资源原始配置。
func TestResourceSummary(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Secret", "metadata": map[string]any{"name": "test"},
		"data": map[string]any{"credential": "sensitive"},
	}}
	_, _, fields := resourceSummary(obj, resourceObservation{})
	if len(fields) != 0 {
		t.Fatal("不应提取非监控字段")
	}
}

// TestSummaryChanges 验证字段变更忽略实时指标并保留实际状态变化。
func TestSummaryChanges(t *testing.T) {
	fields, err := summaryChanges("Deployment", `{"phase":"Running","desired_replicas":3,"cpu_usage_percent":12}`, `{"phase":"Pending","desired_replicas":0,"cpu_usage_percent":14}`)
	if err != nil || len(fields) != 2 || fields[0].Path != "spec.replicas" || fields[0].Before != float64(3) || fields[0].After != float64(0) || fields[1].Path != "status.phase" || changeCategory(fields) != 6 {
		t.Fatalf("变更字段不符: %v, %v", fields, err)
	}
	fields, err = summaryChanges("Deployment", `{}`, `{"ready_replicas":0}`)
	if err != nil || len(fields) != 1 || fields[0].BeforePresent || !fields[0].AfterPresent || fields[0].After != float64(0) || changeCategory(fields) != 3 {
		t.Fatalf("未观测和零值区分错误: %v, %v", fields, err)
	}
}

// TestNodeSummary 验证就绪状态独立于资源压力并保留节点监控字段。
func TestNodeSummary(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": "worker"},
		"spec": map[string]any{"unschedulable": true, "taints": []any{map[string]any{"key": "dedicated", "effect": "NoSchedule"}}},
		"status": map[string]any{
			"capacity":    map[string]any{"cpu": "8", "memory": "32Gi", "pods": "110"},
			"allocatable": map[string]any{"cpu": "6", "memory": "30Gi", "pods": "100"},
			"conditions":  []any{map[string]any{"type": "Ready", "status": "True"}, map[string]any{"type": "MemoryPressure", "status": "True", "reason": "KubeletHasInsufficientMemory"}},
		},
	}}
	pods := []corev1.Pod{
		{Spec: corev1.PodSpec{NodeName: "worker", Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("500m")}, Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1")}}}}}},
		{Spec: corev1.PodSpec{NodeName: "worker"}, Status: corev1.PodStatus{Phase: corev1.PodSucceeded}},
		{Spec: corev1.PodSpec{NodeName: "another"}},
	}
	usage := map[string]metrics.Usage{"worker": {CPU: resource.MustParse("2"), Memory: resource.MustParse("8Gi")}}
	_, _, fields := resourceSummary(obj, resourceObservation{usage: usage, pods: pods})
	if fields["pod_count"] != 1 || fields["cpu_requested_millicores"] != int64(500) || fields["cpu_limit_millicores"] != int64(1000) || fields["cpu_usage_percent"] != float64(25) {
		t.Fatalf("节点容量统计不正确: %+v", fields)
	}
	if fields["ready"] != true || fields["schedulable"] != false || fields["pod_capacity"] != int64(100) || fields["cpu_allocatable_millicores"] != int64(6000) || fields["conditions"] == nil || fields["taints"] == nil {
		t.Fatalf("节点摘要不完整: %+v", fields)
	}
}

// TestMonitorClusterWindows 验证每个集群独立获得监听时间，并限制并发全量采集数量。
func TestMonitorClusterWindows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		clusters := []clusterRecord{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5}}
		var collecting, peak atomic.Int32
		collect := func(ctx context.Context, _ clusterRecord) (resourceWatchPlan, error) {
			count := collecting.Add(1)
			for previous := peak.Load(); count > previous; previous = peak.Load() {
				if peak.CompareAndSwap(previous, count) {
					break
				}
			}
			defer collecting.Add(-1)
			time.Sleep(45 * time.Second)
			return resourceWatchPlan{}, ctx.Err()
		}
		watch := func(ctx context.Context, cluster clusterRecord, _ resourceWatchPlan) error {
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) < 45*time.Second {
				t.Errorf("集群 %d 未获得足够的监听时间", cluster.ID)
			}
			<-ctx.Done()
			return nil
		}
		results, err := observeClusters(t.Context(), clusters, collect, watch)
		if err != nil || len(results) != len(clusters) || peak.Load() != 4 {
			t.Fatalf("多集群观测结果异常: %v, 并发数=%d, err=%v", results, peak.Load(), err)
		}
	})
}
