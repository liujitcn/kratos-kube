package task

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/biz/datasource"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kube-kit/metrics"
)

const defaultTrafficWindow = 5 * time.Minute

// trafficSourceRecord 表示数据库中的 Prometheus 数据源配置。
type trafficSourceRecord struct {
	TenantID     int64
	Name         string
	Endpoint     string
	CredentialID int64
	Config       string
}

// trafficConfig 描述 Prometheus 流量边查询及标签映射。
type trafficConfig struct {
	RequestQuery          string `json:"request_query"`
	ErrorQuery            string `json:"error_query"`
	LatencyP50Query       string `json:"latency_p50_query"`
	LatencyP95Query       string `json:"latency_p95_query"`
	LatencyP99Query       string `json:"latency_p99_query"`
	FromUIDLabel          string `json:"from_uid_label"`
	FromNamespaceLabel    string `json:"from_namespace_label"`
	FromNameLabel         string `json:"from_name_label"`
	ToUIDLabel            string `json:"to_uid_label"`
	ToNamespaceLabel      string `json:"to_namespace_label"`
	ToNameLabel           string `json:"to_name_label"`
	WindowMinutes         int    `json:"window_minutes"`
	RequestValueIsPerSec  bool   `json:"request_value_is_per_second"`
	ErrorValueIsPerSecond bool   `json:"error_value_is_per_second"`
}

// collectTraffic 从已配置 Prometheus 数据源采集流量边快照。
func (s *MonitorTask) collectTraffic(ctx context.Context, cluster clusterRecord, now time.Time) error {
	if s.trafficEdgeSnapshotRepo == nil {
		return nil
	}
	var sources []trafficSourceRecord
	err := s.db.WithContext(ctx).Table("cluster_data_source").Select("tenant_id,name,endpoint,credential_id,config").Where("tenant_id=? AND cluster_id=? AND source_type=1 AND status=1 AND deleted_at=0", cluster.TenantID, cluster.ID).Find(&sources).Error
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		return s.saveTrafficStatus(ctx, cluster, now, "unavailable", false, false, "未配置 Prometheus 流量数据源")
	}
	for _, source := range sources {
		var config trafficConfig
		err = decodeTrafficConfig(source.Config, &config)
		if err != nil {
			if saveErr := s.saveTrafficStatus(ctx, cluster, now, "unavailable", false, false, "Prometheus 流量配置无法解析"); saveErr != nil {
				return saveErr
			}
			continue
		}
		if err = validateTrafficConfig(config); err != nil {
			if saveErr := s.saveTrafficStatus(ctx, cluster, now, "unavailable", false, false, "Prometheus 流量查询未配置"); saveErr != nil {
				return saveErr
			}
			continue
		}
		window := defaultTrafficWindow
		if config.WindowMinutes > 0 {
			window = time.Duration(config.WindowMinutes) * time.Minute
		}
		client, openErr := s.openTrafficSource(ctx, cluster, source)
		if openErr != nil {
			if saveErr := s.saveTrafficStatus(ctx, cluster, now, "rbac_withheld", false, true, "Prometheus 流量数据源无权访问"); saveErr != nil {
				return saveErr
			}
			continue
		}
		if queryErr := s.saveTrafficSource(ctx, client, source, config, cluster, now, window); queryErr != nil {
			if saveErr := s.saveTrafficStatus(ctx, cluster, now, "unavailable", false, false, "Prometheus 流量查询失败"); saveErr != nil {
				return saveErr
			}
		}
	}
	return nil
}

// openTrafficSource 打开带有项目凭据隔离的数据源客户端。
func (s *MonitorTask) openTrafficSource(ctx context.Context, cluster clusterRecord, source trafficSourceRecord) (datasource.Client, error) {
	if source.CredentialID > 0 && s.credentialRepo == nil {
		return datasource.Client{}, fmt.Errorf("数据源凭据仓储不可用")
	}
	return (datasource.Source{ClusterID: cluster.ID, TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, CredentialID: source.CredentialID, Endpoint: source.Endpoint}).Open(ctx, s.credentialRepo)
}

// saveTrafficSource 查询并保存单个 Prometheus 数据源返回的流量边。
func (s *MonitorTask) saveTrafficSource(ctx context.Context, client datasource.Client, source trafficSourceRecord, config trafficConfig, cluster clusterRecord, now time.Time, window time.Duration) error {
	prometheus := metrics.Prometheus{Endpoint: client.Endpoint, HTTP: client.HTTP}
	start := now.Add(-window)
	requestResult, err := prometheus.Range(ctx, config.RequestQuery, start, now, max(time.Minute, window/60))
	if err != nil {
		return err
	}
	requestSeries, err := requestResult.ParseSeries()
	if err != nil {
		return err
	}
	if len(requestSeries) == 0 {
		return s.saveTrafficStatus(ctx, cluster, now, "no_data", false, false, "Prometheus 流量查询没有返回序列")
	}
	seriesQueries := []struct {
		query string
		name  string
	}{
		{query: config.ErrorQuery, name: "error"},
		{query: config.LatencyP50Query, name: "p50"},
		{query: config.LatencyP95Query, name: "p95"},
		{query: config.LatencyP99Query, name: "p99"},
	}
	seriesByName := make(map[string][]metrics.Series, len(seriesQueries))
	for _, item := range seriesQueries {
		if item.query == "" {
			continue
		}
		result, queryErr := prometheus.Range(ctx, item.query, start, now, max(time.Minute, window/60))
		if queryErr != nil {
			return queryErr
		}
		series, parseErr := result.ParseSeries()
		if parseErr != nil {
			return parseErr
		}
		seriesByName[item.name] = series
	}
	errorSeries := indexTrafficSeries(seriesByName["error"], config)
	p50Series := indexTrafficSeries(seriesByName["p50"], config)
	p95Series := indexTrafficSeries(seriesByName["p95"], config)
	p99Series := indexTrafficSeries(seriesByName["p99"], config)
	saved := 0
	for _, series := range requestSeries {
		value, observedAt, ok := latestTrafficSample(series)
		if !ok {
			continue
		}
		key := trafficSeriesKey(series.Labels, config)
		errorValue, _ := indexedTrafficSample(errorSeries[key])
		p50, _ := indexedTrafficSample(p50Series[key])
		p95, _ := indexedTrafficSample(p95Series[key])
		p99, _ := indexedTrafficSample(p99Series[key])
		coverageComplete := trafficMetricAvailable(config.ErrorQuery, errorSeries, key) && trafficMetricAvailable(config.LatencyP50Query, p50Series, key) && trafficMetricAvailable(config.LatencyP95Query, p95Series, key) && trafficMetricAvailable(config.LatencyP99Query, p99Series, key)
		requestCount := value
		errorCount := errorValue
		if config.RequestValueIsPerSec {
			requestCount *= window.Seconds()
		}
		if config.ErrorValueIsPerSecond {
			errorCount *= window.Seconds()
		}
		requestCount = max(requestCount, 0)
		errorCount = max(errorCount, 0)
		rowStatus := "fresh"
		if !coverageComplete {
			rowStatus = "partial"
		}
		rowFreshness := freshness(now, observedAt)
		if rowFreshness == "stale" {
			rowStatus = "stale"
		}
		row := models.TrafficEdgeSnapshot{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ID, Source: source.Name, SourceRef: source.Endpoint, FromUID: series.Labels[config.FromUIDLabel], FromNamespace: series.Labels[config.FromNamespaceLabel], FromName: series.Labels[config.FromNameLabel], ToUID: series.Labels[config.ToUIDLabel], ToNamespace: series.Labels[config.ToNamespaceLabel], ToName: series.Labels[config.ToNameLabel], WindowStart: start, WindowEnd: now, RequestCount: int64(math.Round(requestCount)), ErrorCount: int64(math.Round(errorCount)), LatencyP50Ms: p50, LatencyP95Ms: p95, LatencyP99Ms: p99, Freshness: rowFreshness, Status: rowStatus, CoverageComplete: coverageComplete, ObservedAt: observedAt}
		if row.RequestCount > 0 {
			row.ErrorRate = float64(row.ErrorCount) / float64(row.RequestCount)
		}
		if row.Freshness == "stale" {
			row.Status = "stale"
		}
		if err = s.SaveTrafficEdge(ctx, row); err != nil {
			return err
		}
		saved++
	}
	if saved == 0 {
		return s.saveTrafficStatus(ctx, cluster, now, "no_data", false, false, "Prometheus 流量查询没有有效样本")
	}
	return nil
}

// saveTrafficStatus 将无数据、过期、权限隐藏和采集失败写入可查询 coverage 状态。
func (s *MonitorTask) saveTrafficStatus(ctx context.Context, cluster clusterRecord, now time.Time, status string, complete, withheld bool, summary string) error {
	return s.SaveTrafficEdge(ctx, models.TrafficEdgeSnapshot{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ID, Source: "prometheus", WindowStart: now.Add(-defaultTrafficWindow), WindowEnd: now, Freshness: status, Status: status, CoverageComplete: complete, RBACWithheld: withheld, Summary: summary, ObservedAt: now})
}

// decodeTrafficConfig 兼容直接配置和 traffic 嵌套配置两种格式。
func decodeTrafficConfig(raw string, target *trafficConfig) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("流量数据源配置为空")
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return err
	}
	if nested, ok := values["traffic"]; ok {
		if err := json.Unmarshal(nested, target); err != nil {
			return err
		}
		return nil
	}
	return json.Unmarshal([]byte(raw), target)
}

// validateTrafficConfig 校验流量边查询必需的请求方和目标方身份标签。
func validateTrafficConfig(config trafficConfig) error {
	if config.RequestQuery == "" {
		return fmt.Errorf("请求量查询不能为空")
	}
	if config.FromUIDLabel == "" && config.FromNamespaceLabel == "" && config.FromNameLabel == "" {
		return fmt.Errorf("请求方至少需要一个身份标签")
	}
	if config.ToUIDLabel == "" && config.ToNamespaceLabel == "" && config.ToNameLabel == "" {
		return fmt.Errorf("目标方至少需要一个身份标签")
	}
	if config.WindowMinutes < 0 {
		return fmt.Errorf("流量时间窗口不能为负数")
	}
	return nil
}

// indexTrafficSeries 将 Prometheus 标签序列按流量边身份建立索引。
func indexTrafficSeries(series []metrics.Series, config trafficConfig) map[string][]metrics.Point {
	result := make(map[string][]metrics.Point, len(series))
	for _, item := range series {
		result[trafficSeriesKey(item.Labels, config)] = item.Samples
	}
	return result
}

// trafficSeriesKey 返回一组请求方和被请求方标签的稳定键。
func trafficSeriesKey(labels map[string]string, config trafficConfig) string {
	keys := []string{config.FromUIDLabel, config.FromNamespaceLabel, config.FromNameLabel, config.ToUIDLabel, config.ToNamespaceLabel, config.ToNameLabel}
	values := make([]string, 0, len(keys))
	for _, key := range keys {
		if key == "" {
			values = append(values, "")
			continue
		}
		values = append(values, labels[key])
	}
	return strings.Join(values, "\x00")
}

// latestTrafficSample 返回一个时间序列的最新有效样本。
func latestTrafficSample(series metrics.Series) (float64, time.Time, bool) {
	for index := len(series.Samples) - 1; index >= 0; index-- {
		if series.Samples[index].Valid {
			return series.Samples[index].Value, series.Samples[index].At, true
		}
	}
	return 0, time.Time{}, false
}

// indexedTrafficSample 返回已索引序列的最新有效值。
func indexedTrafficSample(samples []metrics.Point) (float64, bool) {
	for index := len(samples) - 1; index >= 0; index-- {
		if samples[index].Valid {
			return samples[index].Value, true
		}
	}
	return 0, false
}

// trafficMetricAvailable 判断一个可选指标查询是否返回了当前流量边的序列。
func trafficMetricAvailable(query string, series map[string][]metrics.Point, key string) bool {
	if query == "" {
		return true
	}
	_, ok := series[key]
	return ok
}

// freshness 根据观测时间计算数据新鲜度。
func freshness(now, observedAt time.Time) string {
	if observedAt.IsZero() || now.Sub(observedAt) > 15*time.Minute {
		return "stale"
	}
	return "fresh"
}
