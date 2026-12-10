package task

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestWorkloadSummary 验证不同控制器的真实状态及关联 Pod 重启统计。
func TestWorkloadSummary(t *testing.T) {
	cases := []struct {
		kind, group  string
		spec, status map[string]any
		want         map[string]any
	}{
		{"DaemonSet", "apps/v1", map[string]any{}, map[string]any{"desiredNumberScheduled": int64(3), "numberReady": int64(2), "updatedNumberScheduled": int64(1)}, map[string]any{"desired_replicas": int64(3), "ready_replicas": int64(2), "updated_replicas": int64(1)}},
		{"Deployment", "apps/v1", map[string]any{"replicas": int64(3)}, map[string]any{"replicas": int64(3)}, map[string]any{"desired_replicas": int64(3), "ready_replicas": int64(0), "updated_replicas": int64(0)}},
		{"Job", "batch/v1", map[string]any{"completions": int64(2)}, map[string]any{"active": int64(1), "succeeded": int64(1)}, map[string]any{"job_completions": int64(2), "job_active": int64(1), "job_succeeded": int64(1), "job_failed": int64(0)}},
		{"CronJob", "batch/v1", map[string]any{"schedule": "0 * * * *", "suspend": true}, map[string]any{"lastScheduleTime": "2026-12-09T01:00:00Z"}, map[string]any{"cron_schedule": "0 * * * *", "cron_suspended": true, "cron_last_schedule": "2026-12-09T01:00:00Z"}},
	}
	observed := resourceObservation{pods: []corev1.Pod{{ObjectMeta: metav1.ObjectMeta{UID: "pod"}, Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{RestartCount: 2}}, InitContainerStatuses: []corev1.ContainerStatus{{RestartCount: 1}}}}, {ObjectMeta: metav1.ObjectMeta{UID: "other"}, Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{RestartCount: 9}}}}}, owners: map[string]string{"pod": "intermediate", "intermediate": "target"}}
	observed.restarts = workloadRestarts(observed.pods, observed.owners)
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": tc.group, "kind": tc.kind, "metadata": map[string]any{"name": "test", "uid": "target"}, "spec": tc.spec, "status": tc.status}}
			_, _, fields := resourceSummary(obj, observed)
			for key, want := range tc.want {
				if fields[key] != want {
					t.Errorf("%s = %v，期望 %v", key, fields[key], want)
				}
			}
			if fields["restart_count"] != int64(3) {
				t.Errorf("重启统计错误: %v", fields["restart_count"])
			}
			_, _, fields = resourceSummary(obj, resourceObservation{})
			if _, found := fields["restart_count"]; found {
				t.Error("未观测 Pod 时应保留未知重启次数")
			}
		})
	}
}

// TestHPASummary 验证伸缩目标及健康状态来源于 HPA 实际状态。
func TestHPASummary(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "autoscaling/v2", "kind": "HorizontalPodAutoscaler", "metadata": map[string]any{"name": "scale"},
		"spec":   map[string]any{"minReplicas": int64(2), "maxReplicas": int64(8), "scaleTargetRef": map[string]any{"kind": "Deployment", "name": "test"}},
		"status": map[string]any{"currentReplicas": int64(4), "desiredReplicas": int64(6), "conditions": []any{map[string]any{"type": "ScalingActive", "status": "False", "reason": "FailedGetResourceMetric"}}},
	}}
	state, reason, fields := resourceSummary(obj, resourceObservation{})
	if state != 3 || reason != "FailedGetResourceMetric" || fields["hpa_min_replicas"] != int64(2) || fields["hpa_max_replicas"] != int64(8) || fields["hpa_current_replicas"] != int64(4) || fields["hpa_desired_replicas"] != int64(6) || fields["hpa_target_name"] != "test" {
		t.Fatalf("HPA 摘要错误: %d, %s, %v", state, reason, fields)
	}
}
