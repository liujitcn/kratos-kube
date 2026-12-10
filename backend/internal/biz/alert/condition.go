package alert

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Condition 描述监控任务可解释的版本化条件。
type Condition struct {
	Version        int      `json:"version"`
	APIGroup       string   `json:"api_group"`
	Kind           string   `json:"kind"`
	HealthStatuses []int    `json:"health_statuses"`
	Metric         string   `json:"metric"`
	Threshold      *float64 `json:"threshold"`
	EventReason    string   `json:"event_reason"`
	WindowSeconds  int      `json:"window_seconds"`
}

// ParseCondition 校验信号类型对应的资源选择和条件。
func ParseCondition(signal int, config string) (Condition, error) {
	var condition Condition
	err := json.Unmarshal([]byte(config), &condition)
	if err != nil || condition.Version != 1 || condition.Kind == "" || len(condition.Kind) > 128 || len(condition.APIGroup) > 253 {
		return condition, fmt.Errorf("条件版本必须为1且必须指定资源类型")
	}
	valid := false
	switch signal {
	case 1:
		valid = len(condition.HealthStatuses) > 0 && !slices.ContainsFunc(condition.HealthStatuses, func(status int) bool { return status < 1 || status > 6 })
	case 2:
		valid = condition.EventReason != "" && len(condition.EventReason) <= 128 && condition.WindowSeconds > 0 && condition.WindowSeconds <= 86400
	case 3:
		valid = slices.Contains([]string{"cpu_usage_percent", "memory_usage_percent"}, condition.Metric) && condition.Threshold != nil && *condition.Threshold >= 0
	case 4:
		valid = condition.APIGroup == "cert-manager.io" && condition.Kind == "Certificate" && condition.Threshold != nil && *condition.Threshold >= 0
	}
	if !valid {
		return condition, fmt.Errorf("信号类型与告警条件不匹配")
	}
	return condition, nil
}
