package task

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/liujitcn/kube-kit/inventory"
	"github.com/liujitcn/kube-kit/metrics"
	v1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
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
	pods := []v1.Pod{
		{Spec: v1.PodSpec{NodeName: "worker", Containers: []v1.Container{{Resources: v1.ResourceRequirements{Requests: v1.ResourceList{v1.ResourceCPU: resource.MustParse("500m")}, Limits: v1.ResourceList{v1.ResourceCPU: resource.MustParse("1")}}}}}},
		{Spec: v1.PodSpec{NodeName: "worker"}, Status: v1.PodStatus{Phase: v1.PodSucceeded}},
		{Spec: v1.PodSpec{NodeName: "another"}},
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

// TestCollectionCheckpointStatus 验证资源范围读取结果映射到稳定的 checkpoint 状态。
func TestCollectionCheckpointStatus(t *testing.T) {
	for _, tc := range []struct {
		name       string
		collection inventory.Collection
		status     string
		message    string
	}{
		{name: "ready", collection: inventory.Collection{}, status: "ready"},
		{name: "forbidden", collection: inventory.Collection{Err: apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, "demo", errors.New("forbidden"))}, status: "permission_denied", message: "Forbidden"},
		{name: "expired", collection: inventory.Collection{Err: apierrors.NewResourceExpired("expired")}, status: "resync_required", message: "Expired"},
		{name: "failed", collection: inventory.Collection{Err: errors.New("network")}, status: "interrupted", message: "Failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, message := collectionCheckpointStatus(tc.collection)
			if status != tc.status || message != tc.message {
				t.Fatalf("checkpoint 状态映射错误: got %q/%q, want %q/%q", status, message, tc.status, tc.message)
			}
		})
	}
}
