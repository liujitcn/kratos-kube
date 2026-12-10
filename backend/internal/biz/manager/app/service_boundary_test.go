package app

import (
	"testing"
)

// TestObservationViewBoundary 验证资源、告警、事件与变更接口的视图不能越过各自业务表。
func TestObservationViewBoundary(t *testing.T) {
	for _, tc := range []struct {
		table, view string
		valid       bool
	}{
		{"resource_info", "resources", true},
		{"resource_info", "", true},
		{"resource_info", "alerts", false},
		{"resource_event", "events", true},
		{"resource_event", "timeline", false},
		{"alert_record", "active_alerts", true},
		{"alert_record", "history_alerts", true},
		{"resource_info", "history_alerts", false},
		{"alert_record", "events", false},
		{"resource_change", "timeline", true},
		{"resource_change", "nodes", false},
	} {
		_, err := observationView(tc.table, tc.view)
		if (err == nil) != tc.valid {
			t.Errorf("%s/%s: %v, expected valid=%t", tc.table, tc.view, err, tc.valid)
		}
	}
}
