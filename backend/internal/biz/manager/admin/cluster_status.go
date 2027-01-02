package admin

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/datasource"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/projectscope"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kube-kit/metrics"
	"gorm.io/gen/field"
	"gorm.io/gorm"
)

// ClusterStatusCase 提供cluster_status业务查询。
type ClusterStatusCase struct {
	*biz.BaseCase
	clusterCredentialRepo *gendata.ClusterCredentialRepository
	clusterDataSourceRepo *gendata.ClusterDataSourceRepository
	clusterInfoRepo       *gendata.ClusterInfoRepository
	clusterStatusRepo     *gendata.ClusterStatusRepository
	resourceInfoRepo      *gendata.ResourceInfoRepository
}

// NewClusterStatusCase 创建业务查询。
func NewClusterStatusCase(
	baseCase *biz.BaseCase,
	clusterCredentialRepo *gendata.ClusterCredentialRepository,
	clusterDataSourceRepo *gendata.ClusterDataSourceRepository,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	clusterStatusRepo *gendata.ClusterStatusRepository,
	resourceInfoRepo *gendata.ResourceInfoRepository,
) *ClusterStatusCase {
	return &ClusterStatusCase{
		BaseCase:              baseCase,
		clusterCredentialRepo: clusterCredentialRepo,
		clusterDataSourceRepo: clusterDataSourceRepo,
		clusterInfoRepo:       clusterInfoRepo,
		clusterStatusRepo:     clusterStatusRepo,
		resourceInfoRepo:      resourceInfoRepo,
	}
}

// PageClusterStatus 分页查询授权记录。
func (s *ClusterStatusCase) PageClusterStatus(ctx context.Context, req *adminv1.PageClusterStatusRequest) (*adminv1.PageClusterStatusResponse, error) {
	rows, total, err := pageRows[adminv1.ClusterStatus](ctx, s.BaseCase, new(s.clusterStatusRepo.Query(ctx).ClusterStatus.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, clusterstatusRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageClusterStatusResponse{ClusterStatuses: rows, Total: total}, nil
}

// GetClusterStatus 查询指定授权记录。
func (s *ClusterStatusCase) GetClusterStatus(ctx context.Context, req *adminv1.GetClusterStatusRequest) (*adminv1.ClusterStatus, error) {
	return getRow[adminv1.ClusterStatus](ctx, s.BaseCase, new(s.clusterStatusRepo.Query(ctx).ClusterStatus.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, clusterstatusRead, req.GetId())
}

var clusterstatusRead = readSpec{
	table:      models.TableNameClusterStatus,
	project:    false,
	softDelete: false,
	filters:    []string{"tenant_id", "cluster_id"},
	search:     []string{},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  r.connection_status,
  r.health_status,
  r.kube_version,
  r.platform,
  COALESCE(CAST(r.capabilities AS CHAR),'') AS capabilities,
  COALESCE(CAST(r.summary AS CHAR),'') AS summary,
  COALESCE(CAST(r.last_checked_at AS CHAR),'') AS last_checked_at,
  COALESCE(CAST(r.last_connected_at AS CHAR),'') AS last_connected_at,
  COALESCE(CAST(r.last_synced_at AS CHAR),'') AS last_synced_at,
  r.error_message,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at`,
}

type capacityPod struct {
	Namespace, Pod, WorkloadID, WorkloadName, WorkloadKind string
	CPURequest, MemoryRequest                              int64
	CreatedAt, ObservedAt                                  time.Time
}

type capacityGroup struct {
	pod              capacityPod
	current, peak    float64
	covered, members int
}

// GetCapacityRecommendations 使用指定授权集群最近24小时的 Pod 指标生成只读容量建议。
func (s *ClusterStatusCase) GetCapacityRecommendations(ctx context.Context, req *adminv1.GetCapacityRecommendationsRequest) (*adminv1.GetCapacityRecommendationsResponse, error) {
	query, err := projectscope.Query(ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped().As("c").Where(field.NewUnsafeFieldRaw("c.id=? AND c.status=1 AND c.deleted_at=0", req.ClusterId)), "c")
	if err != nil {
		return nil, err
	}
	var cluster struct{ ID int64 }
	err = data.TakeProjection(query.Select(field.NewUnsafeFieldRaw("c.id")), &cluster)
	if err != nil {
		return nil, err
	}
	var source datasource.Source
	err = data.TakeProjection(new(s.clusterDataSourceRepo.Query(ctx).ClusterDataSource.WithContext(ctx).DO).Unscoped().As("d").Select(field.NewUnsafeFieldRaw("d.cluster_id, d.tenant_id, c.project_id, c.name AS cluster_name, COALESCE(d.credential_id,0) AS credential_id,d.endpoint,d.cluster_label,d.cluster_label_value,d.cluster_scope_type")).Join(s.clusterInfoRepo.Query(ctx).ClusterInfo.As("c"), field.NewUnsafeFieldRaw("c.id=d.cluster_id AND c.tenant_id=d.tenant_id")).Where(field.NewUnsafeFieldRaw("d.cluster_id=? AND d.source_type=1 AND d.status=1 AND d.deleted_at=0", cluster.ID)), &source)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &adminv1.GetCapacityRecommendationsResponse{}, nil
	}
	if err != nil {
		return nil, err
	}
	query = new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped().As("p").Select(field.NewUnsafeFieldRaw(`p.namespace,p.name AS pod,CAST(w.id AS CHAR) AS workload_id,w.name AS workload_name,w.kind AS workload_kind,p.object_created_at AS created_at,p.observed_at,
		COALESCE(CAST(JSON_UNQUOTE(JSON_EXTRACT(p.summary,'$.cpu_requested_millicores')) AS SIGNED),0) AS cpu_request,
		COALESCE(CAST(JSON_UNQUOTE(JSON_EXTRACT(p.summary,'$.memory_requested_bytes')) AS SIGNED),0) AS memory_request`)).Join(s.resourceInfoRepo.Query(ctx).ResourceInfo.As("w"), field.NewUnsafeFieldRaw(`w.cluster_id=p.cluster_id AND w.tenant_id=p.tenant_id AND w.api_group='apps' AND w.kind IN ('Deployment','StatefulSet','DaemonSet') AND w.removed_at IS NULL AND JSON_CONTAINS(p.summary, JSON_QUOTE(w.uid), '$.ancestor_uids')`)).Where(field.NewUnsafeFieldRaw("p.cluster_id=? AND p.tenant_id=? AND p.kind='Pod' AND p.api_group='' AND p.removed_at IS NULL AND JSON_UNQUOTE(JSON_EXTRACT(p.summary,'$.phase'))='Running'", cluster.ID, source.TenantID))
	if req.Namespace != "" {
		query = query.Where(field.NewUnsafeFieldRaw("p.namespace=?", req.Namespace))
	}
	var pods []capacityPod
	err = query.Scan(&pods)
	if err != nil {
		return nil, err
	}
	result := &adminv1.GetCapacityRecommendationsResponse{Configured: true}
	var config datasource.Client
	config, err = source.Open(ctx, s.clusterCredentialRepo)
	if err != nil {
		return result, nil
	}
	selector := `container!="",container!="POD"`
	if source.ClusterScopeType == 2 {
		if !capacityLabelPattern.MatchString(source.ClusterLabel) || source.ClusterLabelValue == "" {
			return result, nil
		}
		selector += "," + source.ClusterLabel + "=" + strconv.Quote(source.ClusterLabelValue)
	} else if source.ClusterScopeType != 1 {
		return result, nil
	}
	if req.Namespace != "" {
		selector += ",namespace=" + strconv.Quote(req.Namespace)
	}
	client := metrics.Prometheus{Endpoint: config.Endpoint, HTTP: config.HTTP}
	end := time.Now().UTC()
	for _, metric := range []struct{ name, expression string }{
		{"cpu", fmt.Sprintf(`max_over_time((1000 * sum by (namespace,pod) (rate(container_cpu_usage_seconds_total{%s}[5m])))[15m:1m])`, selector)},
		{"memory", fmt.Sprintf(`max_over_time((sum by (namespace,pod) (container_memory_working_set_bytes{%s}))[15m:1m])`, selector)},
	} {
		var response metrics.QueryResult
		response, err = client.Range(ctx, metric.expression, end.Add(-24*time.Hour), end, 15*time.Minute)
		if err != nil {
			return result, nil
		}
		var series []metrics.Series
		series, err = response.ParseSeries()
		if err != nil {
			return result, nil
		}
		result.Items = append(result.Items, capacityRecommendations(pods, series, metric.name, end)...)
	}
	slices.SortFunc(result.Items, func(a, b *adminv1.CapacityRecommendation) int {
		return strings.Compare(a.Namespace+"/"+a.WorkloadName+"/"+a.Resource, b.Namespace+"/"+b.WorkloadName+"/"+b.Resource)
	})
	result.Available = true
	result.ObservedAt = end.Format(time.RFC3339)
	return result, nil
}

// capacityRecommendations 仅为历史样本覆盖充足的运行工作负载生成预留30%峰值余量的建议。
func capacityRecommendations(pods []capacityPod, series []metrics.Series, resource string, end time.Time) []*adminv1.CapacityRecommendation {
	peaks := make(map[string]float64)
	for _, item := range series {
		var peak float64
		valid := 0
		for _, sample := range item.Samples {
			if sample.Valid && sample.Value >= 0 && !sample.At.Before(end.Add(-24*time.Hour-time.Minute)) && !sample.At.After(end.Add(time.Minute)) {
				valid++
				peak = max(peak, sample.Value)
			}
		}
		if valid >= 78 && peak > 0 {
			peaks[item.Labels["namespace"]+"/"+item.Labels["pod"]] = peak
		}
	}
	groups := make(map[string]*capacityGroup)
	for _, pod := range pods {
		group := groups[pod.WorkloadID]
		if group == nil {
			group = &capacityGroup{pod: pod}
			groups[pod.WorkloadID] = group
		}
		group.members++
		// Pod 名称可能被复用，只有完整存在于历史窗口且近期仍被观测的 Pod 才参与推荐。
		if pod.CreatedAt.IsZero() || pod.CreatedAt.After(end.Add(-24*time.Hour)) || pod.ObservedAt.Before(end.Add(-5*time.Minute)) {
			continue
		}
		request := pod.CPURequest
		if resource == "memory" {
			request = pod.MemoryRequest
		}
		if peak, covered := peaks[pod.Namespace+"/"+pod.Pod]; covered && request > 0 {
			group.current += float64(request)
			group.peak += peak
			group.covered++
		}
	}
	var result []*adminv1.CapacityRecommendation
	for _, group := range groups {
		if group.covered != group.members {
			continue
		}
		suggested := math.Ceil(group.peak * 1.3)
		if suggested <= 0 || suggested > group.current*0.8 || suggested >= math.MaxInt64 || group.current >= math.MaxInt64 {
			continue
		}
		result = append(result, &adminv1.CapacityRecommendation{Namespace: group.pod.Namespace, WorkloadId: group.pod.WorkloadID, WorkloadName: group.pod.WorkloadName, WorkloadKind: group.pod.WorkloadKind, Resource: resource, CurrentRequest: strconv.FormatInt(int64(group.current), 10), SuggestedRequest: strconv.FormatInt(int64(suggested), 10)})
	}
	return result
}

var capacityLabelPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
