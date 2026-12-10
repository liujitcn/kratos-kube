package alert

import "testing"

// TestParseCondition 验证规则配置与实际支持的条件保持一致。
func TestParseCondition(t *testing.T) {
	for _, tc := range []struct {
		signal int
		config string
		valid  bool
	}{
		{1, `{"version":1,"kind":"Pod","health_statuses":[3,4]}`, true},
		{1, `{"version":1,"kind":"Pod","health_statuses":[]}`, false},
		{1, `{"version":1,"kind":"Pod","health_statuses":[0]}`, false},
		{3, `{"version":1,"kind":"Node","metric":"cpu_usage_percent","threshold":80}`, true},
		{3, `{"version":1,"kind":"Node","metric":"cpu_usage_percent"}`, false},
		{3, `{"version":1,"kind":"Node","metric":"memory_usage_percent","threshold":-1}`, false},
		{1, `{"version":2,"kind":"Pod","health_statuses":[3]}`, false},
		{2, `{"version":1,"kind":"Pod","event_reason":"Failed","window_seconds":300}`, true},
		{4, `{"version":1,"api_group":"cert-manager.io","kind":"Certificate","threshold":30}`, true},
	} {
		_, err := ParseCondition(tc.signal, tc.config)
		if (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.config, err)
		}
	}
}
