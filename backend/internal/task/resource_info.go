package task

import (
	"maps"
	"time"

	"github.com/liujitcn/kube-kit/health"
	"github.com/liujitcn/kube-kit/metrics"
	v1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// resourceObservation 保存本轮用于构建资源摘要和关联的已观测数据。
type resourceObservation struct {
	usage     map[string]metrics.Usage
	pods      []v1.Pod
	restarts  map[string]int64
	endpoints []discoveryv1.EndpointSlice
	volumes   map[string]*v1.PersistentVolume
	classes   map[string]*storagev1.StorageClass
	owners    map[string]string
	related   map[string][]string
}

// resourceCategory 将已支持的资源类型归类。
func resourceCategory(group, kind string) int {
	switch group + "/" + kind {
	case "/Namespace":
		return 1
	case "/Node":
		return 2
	case "/Pod", "apps/Deployment", "apps/StatefulSet", "apps/DaemonSet", "apps/ReplicaSet", "batch/Job", "batch/CronJob":
		return 3
	case "/Service", "networking.k8s.io/Ingress", "gateway.networking.k8s.io/Gateway", "discovery.k8s.io/EndpointSlice":
		return 4
	case "/PersistentVolumeClaim", "/PersistentVolume", "storage.k8s.io/StorageClass":
		return 5
	case "/ConfigMap", "/Secret":
		return 6
	default:
		return 7
	}
}

// nodeCapacity 解析节点 CPU 和内存容量。
func nodeCapacity(obj *unstructured.Unstructured) (int64, int64) {
	cpu, _, _ := unstructured.NestedString(obj.Object, "status", "capacity", "cpu")
	memory, _, _ := unstructured.NestedString(obj.Object, "status", "capacity", "memory")
	cpuQuantity, err := resource.ParseQuantity(cpu)
	if err != nil {
		return 0, 0
	}
	var memoryQuantity resource.Quantity
	memoryQuantity, err = resource.ParseQuantity(memory)
	if err != nil {
		return 0, 0
	}
	return cpuQuantity.MilliValue(), memoryQuantity.Value()
}

// resourceSummary 仅投影用于移动端监控的非敏感状态字段。
func resourceSummary(obj *unstructured.Unstructured, observation resourceObservation) (int, string, map[string]any) {
	fields := map[string]any{}
	state := health.Result{Status: health.Unknown}
	if release := obj.GetAnnotations()["meta.helm.sh/release-name"]; release != "" {
		fields["helm_release"] = release
		fields["helm_namespace"] = obj.GetAnnotations()["meta.helm.sh/release-namespace"]
	}
	if value, found, _ := unstructured.NestedString(obj.Object, "status", "phase"); found {
		fields["phase"] = value
	}
	if owners := obj.GetOwnerReferences(); len(owners) > 0 {
		fields["owner_uid"] = string(owners[0].UID)
		fields["owner_name"] = owners[0].Name
		fields["owner_kind"] = owners[0].Kind
	}
	switch obj.GroupVersionKind().Group + "/" + obj.GetKind() {
	case "/Namespace":
		if fields["phase"] == "Active" {
			state = health.Result{Status: health.Healthy, Reason: "Active"}
		}
	case "/Node":
		var value v1.Node
		if runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &value) == nil {
			state = health.Node(&value)
			fields["schedulable"] = !value.Spec.Unschedulable
			conditions := make([]map[string]string, 0, len(value.Status.Conditions))
			abnormal := make([]string, 0)
			for _, condition := range value.Status.Conditions {
				conditions = append(conditions, map[string]string{"type": string(condition.Type), "status": string(condition.Status), "reason": condition.Reason})
				if condition.Type == v1.NodeReady {
					if condition.Status != v1.ConditionUnknown {
						fields["ready"] = condition.Status == v1.ConditionTrue
					}
					if condition.Status != v1.ConditionTrue {
						abnormal = append(abnormal, string(condition.Type))
					}
				} else if condition.Status != v1.ConditionFalse {
					abnormal = append(abnormal, string(condition.Type))
				}
			}
			fields["conditions"], fields["abnormal_conditions"] = conditions, abnormal
			taints := make([]map[string]string, 0, len(value.Spec.Taints))
			for _, taint := range value.Spec.Taints {
				taints = append(taints, map[string]string{"key": taint.Key, "value": taint.Value, "effect": string(taint.Effect)})
			}
			fields["taints"] = taints
			fields["cpu_allocatable_millicores"] = value.Status.Allocatable.Cpu().MilliValue()
			fields["memory_allocatable_bytes"] = value.Status.Allocatable.Memory().Value()
			if limit, ok := value.Status.Allocatable[v1.ResourcePods]; ok {
				fields["pod_capacity"] = limit.Value()
			}
			if observation.pods != nil {
				capacity := metrics.NodeCapacity(&value, observation.pods)
				fields["cpu_requested_millicores"] = capacity.Requests.Cpu().MilliValue()
				fields["memory_requested_bytes"] = capacity.Requests.Memory().Value()
				fields["cpu_limit_millicores"] = capacity.Limits.Cpu().MilliValue()
				fields["memory_limit_bytes"] = capacity.Limits.Memory().Value()
				count := 0
				for _, pod := range observation.pods {
					if pod.Spec.NodeName == value.Name && pod.Status.Phase != v1.PodSucceeded && pod.Status.Phase != v1.PodFailed {
						count++
					}
				}
				fields["pod_count"] = count
			}
		}
		cpu, memory := nodeCapacity(obj)
		fields["cpu_capacity_millicores"], fields["memory_capacity_bytes"] = cpu, memory
		if sample, ok := observation.usage[obj.GetName()]; ok && cpu > 0 && memory > 0 {
			fields["cpu_used_millicores"] = sample.CPU.MilliValue()
			fields["memory_used_bytes"] = sample.Memory.Value()
			fields["cpu_usage_percent"] = float64(sample.CPU.MilliValue()) * 100 / float64(cpu)
			fields["memory_usage_percent"] = float64(sample.Memory.Value()) * 100 / float64(memory)
		}
	case "/Pod":
		var value v1.Pod
		if runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &value) == nil {
			state = health.Pod(&value)
			fields["node_name"] = value.Spec.NodeName
			requests, _ := metrics.PodResources(&value)
			fields["cpu_requested_millicores"] = requests.Cpu().MilliValue()
			fields["memory_requested_bytes"] = requests.Memory().Value()
			restarts := int32(0)
			for _, status := range value.Status.ContainerStatuses {
				restarts += status.RestartCount
			}
			for _, status := range value.Status.InitContainerStatuses {
				restarts += status.RestartCount
			}
			fields["restart_count"] = restarts
			ready := 0
			for _, status := range value.Status.ContainerStatuses {
				if status.Ready {
					ready++
				}
			}
			fields["ready_containers"] = ready
			fields["container_count"] = len(value.Spec.Containers)
		}
	case "apps/Deployment", "apps/StatefulSet", "apps/DaemonSet", "apps/ReplicaSet", "batch/Job", "batch/CronJob":
		state = workloadSummary(obj, fields, observation)
	case "autoscaling/HorizontalPodAutoscaler":
		state = hpaSummary(obj, fields)
	case "helm.toolkit.fluxcd.io/HelmRelease", "helm.storage/HelmRelease":
		if obj.GetAPIVersion() == "helm.storage/v1" {
			fields["revision"], _, _ = unstructured.NestedString(obj.Object, "status", "revision")
			fields["version_history"], _, _ = unstructured.NestedSlice(obj.Object, "status", "history")
			for _, key := range []string{"chart_name", "chart_version", "app_version"} {
				if value, found, _ := unstructured.NestedString(obj.Object, "status", key); found {
					fields[key] = value
				}
			}
			switch fields["phase"] {
			case "deployed":
				state = health.Result{Status: health.Healthy, Reason: "Deployed"}
			case "failed":
				state = health.Result{Status: health.Unhealthy, Reason: "Failed"}
			case "pending-install", "pending-upgrade", "pending-rollback":
				state = health.Result{Status: health.Progressing, Reason: "Pending"}
			}
			addDeliverySummary(obj, fields)
			break
		}
		state = gitOpsSummary(obj, fields)
		addDeliverySummary(obj, fields)
	case "argoproj.io/Application", "kustomize.toolkit.fluxcd.io/Kustomization":
		state = gitOpsSummary(obj, fields)
		addDeliverySummary(obj, fields)
	case "aquasecurity.github.io/VulnerabilityReport", "aquasecurity.github.io/ClusterVulnerabilityReport":
		addVulnerabilitySummary(obj, fields)
	case "/Secret":
		// 普通 Secret 只提供元数据，TLS 仅使用独立采集流程生成的公开摘要。
		if summary, ok := obj.Object["certificate_summary"].(map[string]any); ok {
			maps.Copy(fields, summary)
		}
	case "/Service", "networking.k8s.io/Ingress", "discovery.k8s.io/EndpointSlice", "gateway.networking.k8s.io/Gateway":
		state = networkSummary(obj, fields, observation.endpoints)
	case "/PersistentVolumeClaim", "/PersistentVolume", "storage.k8s.io/StorageClass":
		state = storageSummary(obj, fields, observation.volumes, observation.classes)
	case "cert-manager.io/Certificate":
		if value, found, _ := unstructured.NestedString(obj.Object, "status", "notAfter"); found {
			if deadline, err := time.Parse(time.RFC3339, value); err == nil {
				fields["certificate_not_after"] = deadline.UTC().Format(time.RFC3339)
			}
		}
		if value, found, _ := unstructured.NestedSlice(obj.Object, "spec", "dnsNames"); found {
			fields["dns_names"] = value
		}

	}
	status := map[health.Status]int{health.Healthy: 1, health.Progressing: 2, health.Degraded: 3, health.Unhealthy: 4, health.Suspended: 5, health.Missing: 6, health.Unknown: 7}[state.Status]
	if status == 0 {
		status = 7
	}
	return status, state.Reason, fields
}

// resourceAncestors 获取已观测资源的所有已知控制器祖先，循环引用时终止。
func resourceAncestors(uid string, owners map[string]string) []string {
	seen := map[string]bool{uid: true}
	result := []string{}
	for parent := owners[uid]; parent != "" && !seen[parent]; parent = owners[parent] {
		seen[parent] = true
		result = append(result, parent)
	}
	return result
}

// addDeliverySummary 从 Helm/GitOps 资源提取非敏感的期望、观测和来源版本。
func addDeliverySummary(obj *unstructured.Unstructured, fields map[string]any) {
	apiGroup := obj.GroupVersionKind().Group
	fields["delivery_source_type"] = deliverySourceType(apiGroup, obj.GetKind())
	switch apiGroup + "/" + obj.GetKind() {
	case "argoproj.io/Application":
		repoURL, _, _ := unstructured.NestedString(obj.Object, "spec", "source", "repoURL")
		targetRevision, _, _ := unstructured.NestedString(obj.Object, "spec", "source", "targetRevision")
		observedRevision, _, _ := unstructured.NestedString(obj.Object, "status", "sync", "revision")
		fields["delivery_source_ref"] = repoURL
		fields["delivery_source_revision"] = targetRevision
		fields["delivery_expected_version"] = targetRevision
		fields["delivery_observed_version"] = observedRevision
	case "kustomize.toolkit.fluxcd.io/Kustomization":
		name, _, _ := unstructured.NestedString(obj.Object, "spec", "sourceRef", "name")
		path, _, _ := unstructured.NestedString(obj.Object, "spec", "path")
		observedRevision, _, _ := unstructured.NestedString(obj.Object, "status", "lastAppliedRevision")
		fields["delivery_source_ref"] = name
		fields["delivery_source_revision"] = observedRevision
		fields["delivery_expected_version"] = ""
		if path != "" {
			fields["delivery_source_ref"] = name + ":" + path
		}
		fields["delivery_observed_version"] = observedRevision
	case "helm.toolkit.fluxcd.io/HelmRelease":
		name, _, _ := unstructured.NestedString(obj.Object, "spec", "chart", "spec", "sourceRef", "name")
		expectedVersion, _, _ := unstructured.NestedString(obj.Object, "spec", "chart", "spec", "version")
		observedRevision, _, _ := unstructured.NestedString(obj.Object, "status", "lastAppliedRevision")
		if observedRevision == "" {
			observedRevision, _, _ = unstructured.NestedString(obj.Object, "status", "lastAttemptedRevision")
		}
		fields["delivery_source_ref"] = name
		fields["delivery_source_revision"] = observedRevision
		fields["delivery_expected_version"] = expectedVersion
		fields["delivery_observed_version"] = observedRevision
	case "helm.storage/HelmRelease":
		fields["delivery_source_ref"] = fields["helm_release"]
		fields["delivery_source_revision"] = fields["revision"]
		fields["delivery_expected_version"] = ""
		fields["delivery_observed_version"] = fields["revision"]
	}
	expected, _ := fields["delivery_expected_version"].(string)
	observed, _ := fields["delivery_observed_version"].(string)
	status := "unknown"
	if expected != "" && observed != "" {
		status = "synced"
		if expected != observed {
			status = "drifted"
		}
	}
	if phase, _ := fields["phase"].(string); phase == "failed" || phase == "Degraded" {
		status = "unknown"
	}
	fields["delivery_drift_status"] = status
}

// deliverySourceType 将外部控制器的 API 组映射为稳定的领域来源类型。
func deliverySourceType(apiGroup, kind string) string {
	switch apiGroup + "/" + kind {
	case "argoproj.io/Application":
		return "argo_application"
	case "kustomize.toolkit.fluxcd.io/Kustomization":
		return "flux_kustomization"
	case "helm.toolkit.fluxcd.io/HelmRelease":
		return "flux_helm_release"
	case "helm.storage/HelmRelease":
		return "helm_release"
	default:
		return apiGroup
	}
}

// addVulnerabilitySummary 从 Trivy CRD 提取脱敏漏洞字段，避免持久化原始对象。
func addVulnerabilitySummary(obj *unstructured.Unstructured, fields map[string]any) {
	artifact, _, _ := unstructured.NestedMap(obj.Object, "report", "artifact")
	repository := firstString(artifact, "repository")
	tag := firstString(artifact, "tag")
	image := firstString(artifact, "repository_tag")
	if image == "" && repository != "" && tag != "" {
		image = repository + ":" + tag
	}
	fields["vulnerability_image"] = firstString(map[string]any{"image": image, "repository": repository, "tag": tag}, "image", "repository", "tag")
	scanner, _, _ := unstructured.NestedMap(obj.Object, "report", "scanner")
	fields["vulnerability_scanner"] = firstString(scanner, "name", "vendor")
	fields["vulnerability_scanner_version"] = firstString(scanner, "version")
	items, _, _ := unstructured.NestedSlice(obj.Object, "report", "vulnerabilities")
	fields["vulnerability_items"] = sanitizeVulnerabilityItems(items)
}

// firstString 从对象中按顺序读取第一个字符串字段。
func firstString(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

// sanitizeVulnerabilityItems 保留漏洞结果所需的公开字段。
func sanitizeVulnerabilityItems(items []any) []map[string]string {
	result := make([]map[string]string, 0, len(items))
	for _, item := range items {
		value, ok := item.(map[string]any)
		if !ok {
			continue
		}
		row := map[string]string{}
		for target, source := range map[string]string{"vulnerability_id": "vulnerabilityID", "package_name": "pkgName", "installed_version": "installedVersion", "fixed_version": "fixedVersion", "severity": "severity"} {
			if text, ok := value[source].(string); ok {
				row[target] = text
			}
		}
		if row["vulnerability_id"] != "" {
			result = append(result, row)
		}
	}
	return result
}
