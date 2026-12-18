package task

import (
	"testing"
	"time"

	"github.com/liujitcn/kube-kit/metrics"
)

// TestDecodeTrafficConfig 验证流量配置支持直接字段和 traffic 嵌套字段两种格式。
func TestDecodeTrafficConfig(t *testing.T) {
	for _, raw := range []string{
		`{"request_query":"rate(requests_total[5m])","from_name_label":"source","to_name_label":"destination"}`,
		`{"traffic":{"request_query":"rate(requests_total[5m])","from_name_label":"source","to_name_label":"destination"}}`,
	} {
		var config trafficConfig
		if err := decodeTrafficConfig(raw, &config); err != nil {
			t.Fatal(err)
		}
		if err := validateTrafficConfig(config); err != nil {
			t.Fatal(err)
		}
	}
}

// TestValidateTrafficConfig 验证无边身份标签的配置被拒绝，避免不同序列被合并。
func TestValidateTrafficConfig(t *testing.T) {
	base := trafficConfig{RequestQuery: "up", FromNameLabel: "source", ToNameLabel: "destination"}
	if err := validateTrafficConfig(base); err != nil {
		t.Fatal(err)
	}
	for _, config := range []trafficConfig{
		{FromNameLabel: "source", ToNameLabel: "destination"},
		{RequestQuery: "up", ToNameLabel: "destination"},
		{RequestQuery: "up", FromNameLabel: "source", WindowMinutes: -1},
	} {
		if err := validateTrafficConfig(config); err == nil {
			t.Fatalf("无效配置未被拒绝: %+v", config)
		}
	}
}

// TestTrafficSeriesKey 验证请求方和目标方标签共同决定流量边身份。
func TestTrafficSeriesKey(t *testing.T) {
	config := trafficConfig{FromNameLabel: "source", ToNameLabel: "destination"}
	first := trafficSeriesKey(map[string]string{"source": "api", "destination": "db"}, config)
	second := trafficSeriesKey(map[string]string{"source": "web", "destination": "db"}, config)
	if first == second {
		t.Fatalf("不同请求方不应合并: %q", first)
	}
	if trafficSeriesKey(map[string]string{"source": "api", "destination": "db"}, config) != first {
		t.Fatal("相同标签未生成稳定键")
	}
}

// TestTrafficSamples 验证最新有效样本、新鲜度和可选指标覆盖判断。
func TestTrafficSamples(t *testing.T) {
	now := time.Date(2026, time.December, 17, 10, 0, 0, 0, time.UTC)
	series := metrics.Series{Samples: []metrics.Point{{At: now.Add(-20 * time.Minute), Value: 1, Valid: true}, {At: now.Add(-1 * time.Minute), Value: 2, Valid: true}}}
	value, observedAt, ok := latestTrafficSample(series)
	if !ok || value != 2 || !observedAt.Equal(now.Add(-time.Minute)) {
		t.Fatalf("最新样本错误: %v %s %v", value, observedAt, ok)
	}
	if freshness(now, observedAt) != "fresh" || freshness(now, now.Add(-16*time.Minute)) != "stale" {
		t.Fatal("新鲜度判断错误")
	}
	seriesByKey := map[string][]metrics.Point{"edge": series.Samples}
	if !trafficMetricAvailable("", nil, "edge") || !trafficMetricAvailable("query", seriesByKey, "edge") || trafficMetricAvailable("query", seriesByKey, "missing") {
		t.Fatal("可选指标覆盖判断错误")
	}
}
