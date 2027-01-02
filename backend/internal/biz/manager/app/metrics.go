package app

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/datasource"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kube-kit/metrics"
	"gorm.io/gen/field"
)

// MetricsCase 提供已授权集群的数据源指标查询。
type MetricsCase struct {
	*biz.BaseCase
	clusterCredentialRepo *data.ClusterCredentialRepository
	clusterDataSourceRepo *data.ClusterDataSourceRepository
	clusterInfoRepo       *data.ClusterInfoRepository
	resourceInfoRepo      *data.ResourceInfoRepository
	resource              *ResourceInfoCase
}

// NewMetricsCase 创建指标查询业务。
func NewMetricsCase(
	baseCase *biz.BaseCase,
	clusterCredentialRepo *data.ClusterCredentialRepository,
	clusterDataSourceRepo *data.ClusterDataSourceRepository,
	clusterInfoRepo *data.ClusterInfoRepository,
	resourceInfoRepo *data.ResourceInfoRepository,
	resource *ResourceInfoCase,
) *MetricsCase {
	return &MetricsCase{
		BaseCase:              baseCase,
		clusterCredentialRepo: clusterCredentialRepo,
		clusterDataSourceRepo: clusterDataSourceRepo,
		clusterInfoRepo:       clusterInfoRepo,
		resourceInfoRepo:      resourceInfoRepo,
		resource:              resource,
	}
}

// GetMetricTrend 查询授权集群已配置的 Prometheus 指标，使用固定查询表达式。
func (s *MetricsCase) GetMetricTrend(ctx context.Context, req *appv1.GetMetricTrendRequest) (*appv1.GetMetricTrendResponse, error) {
	var err error
	podScope, nodeScope, volumeScope := "", "", ""
	clusterID := req.GetClusterId()
	if req.GetResourceId() != "" {
		var response *appv1.GetResourceResponse
		response, err = s.resource.GetResource(ctx, &appv1.GetResourceRequest{Id: req.GetResourceId(), View: "resources"})
		if err != nil {
			return nil, err
		}
		resource := response.Resource
		clusterID = resource.ClusterId
		switch resource.ApiGroup + "/" + resource.Kind {
		case "/Node":
			nodeScope = ",node=" + strconv.Quote(resource.Name)
		case "/PersistentVolumeClaim":
			volumeScope = ",namespace=" + strconv.Quote(resource.Namespace) + ",persistentvolumeclaim=" + strconv.Quote(resource.Name)
		case "/Pod", "apps/Deployment", "apps/StatefulSet", "apps/DaemonSet", "apps/ReplicaSet", "batch/Job", "batch/CronJob":
			var names []string
			if resource.Kind == "Pod" {
				names = []string{resource.Name}
			} else {
				err = new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped().Where(field.NewUnsafeFieldRaw("cluster_id=? AND tenant_id=(SELECT tenant_id FROM cluster_info WHERE id=?) AND namespace=? AND api_group='' AND kind='Pod' AND removed_at IS NULL AND JSON_CONTAINS(summary, JSON_QUOTE(?), '$.ancestor_uids')", clusterID, clusterID, resource.Namespace, resource.ResourceUid)).Limit(1001).Pluck(field.NewField("", "name"), &names)
				if err != nil {
					return nil, err
				}
			}
			if len(names) == 0 {
				return &appv1.GetMetricTrendResponse{}, nil
			}
			if len(names) > 1000 {
				return nil, errorsx.InvalidArgument("工作负载 Pod 数量超出趋势查询范围")
			}
			for i, name := range names {
				names[i] = regexp.QuoteMeta(name)
			}
			podScope = ",namespace=" + strconv.Quote(resource.Namespace) + ",pod=~" + strconv.Quote(strings.Join(names, "|"))
		default:
			return &appv1.GetMetricTrendResponse{}, nil
		}
	}
	query := new(s.clusterDataSourceRepo.Query(ctx).ClusterDataSource.WithContext(ctx).DO).Unscoped().As("d").Select(field.NewUnsafeFieldRaw("d.cluster_id, d.tenant_id, c.project_id, c.name AS cluster_name, COALESCE(d.credential_id,0) AS credential_id,d.endpoint,d.cluster_label,d.cluster_label_value,d.cluster_scope_type")).Join(s.clusterInfoRepo.Query(ctx).ClusterInfo.As("c"), field.NewUnsafeFieldRaw("c.id=d.cluster_id AND c.tenant_id=d.tenant_id")).Where(field.NewUnsafeFieldRaw("d.source_type=1 AND d.status=1 AND d.deleted_at=0"))
	query, err = clusterQuery(ctx, s.BaseCase, query, false)
	if err != nil {
		return nil, err
	}
	if clusterID != "" {
		query = query.Where(field.NewUnsafeFieldRaw("d.cluster_id=?", clusterID))
	}
	var sources []datasource.Source
	err = query.Scan(&sources)
	if err != nil {
		return nil, err
	}
	result := &appv1.GetMetricTrendResponse{}
	hours := req.GetHours()
	if hours == 0 {
		hours = 1
	}
	if hours != 1 && hours != 6 && hours != 24 {
		return nil, errorsx.InvalidArgument("不支持的指标时间范围")
	}
	end := time.Now().UTC()
	start := end.Add(-time.Duration(hours) * time.Hour)
	for _, source := range sources {
		var series []*appv1.MetricTrend
		series, err = s.queryTrend(ctx, source, start, end, podScope, nodeScope, volumeScope)
		if err != nil {
			return nil, errorsx.Internal("指标服务暂不可用")
		}
		result.Series = append(result.Series, series...)
	}
	return result, nil
}

// queryTrend 使用集群专属数据源或明确的共享集群标签隔离指标查询结果。
func (s *MetricsCase) queryTrend(ctx context.Context, source datasource.Source, start, end time.Time, podScope, nodeScope, volumeScope string) ([]*appv1.MetricTrend, error) {
	clientConfig, err := source.Open(ctx, s.clusterCredentialRepo)
	if err != nil {
		return nil, err
	}
	scope := ""
	if source.ClusterScopeType == 2 {
		if !metricLabelPattern.MatchString(source.ClusterLabel) || source.ClusterLabelValue == "" {
			return nil, fmt.Errorf("缺少共享数据源集群标签")
		}
		scope = "," + source.ClusterLabel + "=" + strconv.Quote(source.ClusterLabelValue)
	} else if source.ClusterScopeType != 1 {
		return nil, fmt.Errorf("数据源范围无效")
	}
	client := metrics.Prometheus{Endpoint: clientConfig.Endpoint, HTTP: clientConfig.HTTP}
	expressions := []struct{ metric, expression string }{
		{"cpu", fmt.Sprintf(`100 * sum(rate(container_cpu_usage_seconds_total{container!="",container!="POD"%s}[5m])) / sum(kube_node_status_allocatable{resource="cpu",unit="core"%s})`, scope, scope)},
		{"memory", fmt.Sprintf(`100 * sum(container_memory_working_set_bytes{container!="",container!="POD"%s}) / sum(kube_node_status_allocatable{resource="memory",unit="byte"%s})`, scope, scope)},
	}
	if podScope != "" {
		selector := scope + podScope
		expressions[0] = struct{ metric, expression string }{"cpu", fmt.Sprintf(`100 * sum(rate(container_cpu_usage_seconds_total{container!="",container!="POD"%s}[5m])) / sum(kube_pod_container_resource_requests{resource="cpu",unit="core"%s})`, selector, selector)}
		expressions[1] = struct{ metric, expression string }{"memory", fmt.Sprintf(`100 * sum(container_memory_working_set_bytes{container!="",container!="POD"%s}) / sum(kube_pod_container_resource_requests{resource="memory",unit="byte"%s})`, selector, selector)}
	}
	if nodeScope != "" {
		selector := scope + nodeScope
		expressions[0].expression = fmt.Sprintf(`100 * sum(rate(container_cpu_usage_seconds_total{container!="",container!="POD"%s}[5m])) / sum(kube_node_status_allocatable{resource="cpu",unit="core"%s})`, selector, selector)
		expressions[1].expression = fmt.Sprintf(`100 * sum(container_memory_working_set_bytes{container!="",container!="POD"%s}) / sum(kube_node_status_allocatable{resource="memory",unit="byte"%s})`, selector, selector)
	}
	if volumeScope != "" {
		selector := scope + volumeScope
		expressions = []struct{ metric, expression string }{{"volume", fmt.Sprintf(`100 * max(kubelet_volume_stats_used_bytes{%s}) / max(kubelet_volume_stats_capacity_bytes{%s})`, strings.TrimPrefix(selector, ","), strings.TrimPrefix(selector, ","))}}
	}
	result := make([]*appv1.MetricTrend, 0, len(expressions))
	for _, expr := range expressions {
		var response metrics.QueryResult
		response, err = client.Range(ctx, expr.expression, start, end, max(time.Minute, (end.Sub(start))/60))
		if err != nil {
			return nil, err
		}
		var series []metrics.Series
		series, err = response.ParseSeries()
		if err != nil {
			return nil, err
		}
		item := &appv1.MetricTrend{ClusterId: strconv.FormatInt(source.ClusterID, 10), ClusterName: source.ClusterName, Metric: expr.metric}
		if len(series) == 1 {
			for _, sample := range series[0].Samples {
				if sample.Valid {
					item.Points = append(item.Points, &appv1.MetricPoint{Time: sample.At.Format(time.RFC3339), Value: sample.Value})
				}
			}
		}
		result = append(result, item)
	}
	return result, nil
}

var metricLabelPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
