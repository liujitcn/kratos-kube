package task

import (
	"github.com/liujitcn/kube-kit/health"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// workloadSummary 投影控制器副本、任务进度及当前关联 Pod 的重启次数。
func workloadSummary(obj *unstructured.Unstructured, fields map[string]any, observation resourceObservation) health.Result {
	status, observed, _ := unstructured.NestedMap(obj.Object, "status")
	switch obj.GetKind() {
	case "Deployment", "StatefulSet", "ReplicaSet":
		if replicas, found, _ := unstructured.NestedInt64(obj.Object, "spec", "replicas"); found {
			fields["desired_replicas"] = replicas
		}
		if observed {
			for key, name := range map[string]string{"readyReplicas": "ready_replicas", "availableReplicas": "available_replicas"} {
				value, _ := status[key].(int64)
				fields[name] = value
			}
			if obj.GetKind() != "ReplicaSet" {
				value, _ := status["updatedReplicas"].(int64)
				fields["updated_replicas"] = value
			}
		}
	case "DaemonSet":
		if observed {
			for key, name := range map[string]string{"desiredNumberScheduled": "desired_replicas", "numberReady": "ready_replicas", "numberAvailable": "available_replicas", "updatedNumberScheduled": "updated_replicas"} {
				value, _ := status[key].(int64)
				fields[name] = value
			}
		}
	case "Job":
		if completions, found, _ := unstructured.NestedInt64(obj.Object, "spec", "completions"); found {
			fields["job_completions"] = completions
		}
		if observed {
			for key, name := range map[string]string{"active": "job_active", "succeeded": "job_succeeded", "failed": "job_failed"} {
				value, _ := status[key].(int64)
				fields[name] = value
			}
		}
	case "CronJob":
		if schedule, found, _ := unstructured.NestedString(obj.Object, "spec", "schedule"); found {
			fields["cron_schedule"] = schedule
			suspended, _, _ := unstructured.NestedBool(obj.Object, "spec", "suspend")
			fields["cron_suspended"] = suspended
		}
		if observed {
			active, _ := status["active"].([]any)
			fields["cron_active"] = len(active)
			for key, name := range map[string]string{"lastScheduleTime": "cron_last_schedule", "lastSuccessfulTime": "cron_last_success"} {
				if value, ok := status[key].(string); ok {
					fields[name] = value
				}
			}
		}
	}
	if observation.restarts != nil {
		fields["restart_count"] = observation.restarts[string(obj.GetUID())]
	}
	return health.Workload(obj)
}

// hpaSummary 投影自动伸缩范围、目标、期望和当前副本及伸缩条件。
func hpaSummary(obj *unstructured.Unstructured, fields map[string]any) health.Result {
	if maximum, found, _ := unstructured.NestedInt64(obj.Object, "spec", "maxReplicas"); found {
		minimum, found, _ := unstructured.NestedInt64(obj.Object, "spec", "minReplicas")
		if !found {
			minimum = 1
		}
		fields["hpa_min_replicas"], fields["hpa_max_replicas"] = minimum, maximum
	}
	for key, name := range map[string]string{"kind": "hpa_target_kind", "name": "hpa_target_name"} {
		if value, found, _ := unstructured.NestedString(obj.Object, "spec", "scaleTargetRef", key); found {
			fields[name] = value
		}
	}
	for key, name := range map[string]string{"currentReplicas": "hpa_current_replicas", "desiredReplicas": "hpa_desired_replicas"} {
		if value, found, _ := unstructured.NestedInt64(obj.Object, "status", key); found {
			fields[name] = value
		}
	}
	conditions, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
	state := health.Result{Status: health.Unknown, Reason: "NotObserved"}
	for _, raw := range conditions {
		condition, ok := raw.(map[string]any)
		if !ok || (condition["type"] != "ScalingActive" && condition["type"] != "AbleToScale") {
			continue
		}
		reason, _ := condition["reason"].(string)
		if condition["status"] == "False" {
			return health.Result{Status: health.Degraded, Reason: reason}
		}
		if condition["type"] == "ScalingActive" && condition["status"] == "True" {
			state = health.Result{Status: health.Healthy, Reason: reason}
		}
	}
	return state
}

// workloadRestarts 按控制器 UID 汇总已观测 Pod 的容器重启次数。
func workloadRestarts(pods []corev1.Pod, owners map[string]string) map[string]int64 {
	if pods == nil {
		return nil
	}
	result := map[string]int64{}
	for _, pod := range pods {
		var restarts int64
		for _, container := range pod.Status.ContainerStatuses {
			restarts += int64(container.RestartCount)
		}
		for _, container := range pod.Status.InitContainerStatuses {
			restarts += int64(container.RestartCount)
		}
		for _, uid := range resourceAncestors(string(pod.UID), owners) {
			result[uid] += restarts
		}
	}
	return result
}
