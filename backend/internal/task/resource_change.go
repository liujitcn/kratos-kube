package task

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// fieldDifference 保存经筛选的字段前后值及观测存在性。
type fieldDifference struct {
	Path          string `json:"path"`
	Before        any    `json:"before"`
	After         any    `json:"after"`
	BeforePresent bool   `json:"before_present"`
	AfterPresent  bool   `json:"after_present"`
}

// summaryChanges 比较已持久化的监控投影字段，保留可观测的前后值。
func summaryChanges(kind, before, after string) ([]fieldDifference, error) {
	oldFields, newFields := map[string]any{}, map[string]any{}
	var err error
	if before != "" {
		err = json.Unmarshal([]byte(before), &oldFields)
		if err != nil {
			return nil, err
		}
	}
	err = json.Unmarshal([]byte(after), &newFields)
	if err != nil {
		return nil, err
	}
	all := make(map[string]any, len(oldFields)+len(newFields))
	maps.Copy(all, oldFields)
	maps.Copy(all, newFields)
	changed := make([]fieldDifference, 0)
	for _, key := range slices.Sorted(maps.Keys(all)) {
		if slices.Contains([]string{"cpu_usage_percent", "memory_usage_percent", "cpu_used_millicores", "memory_used_bytes", "ancestor_uids", "related_uids"}, key) {
			continue
		}
		oldValue, oldPresent := oldFields[key]
		newValue, newPresent := newFields[key]
		if oldPresent == newPresent && reflect.DeepEqual(oldValue, newValue) {
			continue
		}
		changed = append(changed, fieldDifference{Path: summaryPath(kind, key), Before: oldValue, After: newValue, BeforePresent: oldPresent, AfterPresent: newPresent})
	}
	return changed, nil
}

// summaryPath 将直接观测字段映射至 Kubernetes 字段路径，聚合字段保留摘要路径。
func summaryPath(kind, key string) string {
	if kind == "DaemonSet" {
		switch key {
		case "desired_replicas":
			return "status.desiredNumberScheduled"
		case "ready_replicas":
			return "status.numberReady"
		case "available_replicas":
			return "status.numberAvailable"
		case "updated_replicas":
			return "status.updatedNumberScheduled"
		}
	}
	switch key {
	case "desired_replicas":
		return "spec.replicas"
	case "ready_replicas":
		return "status.readyReplicas"
	case "available_replicas":
		return "status.availableReplicas"
	case "updated_replicas":
		return "status.updatedReplicas"
	case "phase":
		return "status.phase"
	case "node_name":
		return "spec.nodeName"
	case "taints":
		return "spec.taints"
	case "conditions":
		return "status.conditions"
	case "job_completions":
		return "spec.completions"
	case "job_active":
		return "status.active"
	case "job_succeeded":
		return "status.succeeded"
	case "job_failed":
		return "status.failed"
	case "cron_schedule":
		return "spec.schedule"
	case "cron_suspended":
		return "spec.suspend"
	case "cron_last_schedule":
		return "status.lastScheduleTime"
	case "cron_last_success":
		return "status.lastSuccessfulTime"
	default:
		return "summary." + key
	}
}

// changeCategory 根据观测字段路径确定单一或混合变更分类。
func changeCategory(fields []fieldDifference) int {
	category := 1
	for _, field := range fields {
		current := 5
		switch {
		case strings.HasPrefix(field.Path, "spec."):
			current = 2
		case strings.HasPrefix(field.Path, "status."):
			current = 3
		case strings.HasPrefix(field.Path, "metadata."):
			current = 4
		}
		if category != 1 && category != current {
			return 6
		}
		category = current
	}
	return category
}
