package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
	"github.com/liujitcn/kratos-kube/backend/internal/data/testutil"
	"github.com/liujitcn/kube-kit/metrics"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// TestCapacityRecommendations 验证历史覆盖、Pod 身份约束及峰值余量。
func TestCapacityRecommendations(t *testing.T) {
	end := time.Now().UTC()
	pods := []capacityPod{{Namespace: "default", Pod: "a", WorkloadID: "1", WorkloadName: "example", CPURequest: 1000, CreatedAt: end.Add(-25 * time.Hour), ObservedAt: end}}
	series := []metrics.Series{{Labels: map[string]string{"namespace": "default", "pod": "a"}}}
	for i := range 97 {
		series[0].Samples = append(series[0].Samples, metrics.Point{At: end.Add(-time.Duration(i) * 15 * time.Minute), Valid: true, Value: 300})
	}
	result := capacityRecommendations(pods, series, "cpu", end)
	if len(result) != 1 || result[0].CurrentRequest != "1000" || result[0].SuggestedRequest != "390" {
		t.Fatalf("容量建议不正确: %v", result)
	}
	series[0].Samples = series[0].Samples[:77]
	if len(capacityRecommendations(pods, series, "cpu", end)) != 0 {
		t.Fatal("历史样本不足不应生成容量建议")
	}
	pods[0].CreatedAt = end.Add(-time.Hour)
	series[0].Samples = append(series[0].Samples, metrics.Point{At: end.Add(-20 * time.Hour), Valid: true, Value: 300})
	if len(capacityRecommendations(pods, series, "cpu", end)) != 0 {
		t.Fatal("新建 Pod 不应使用整个历史窗口的数据生成建议")
	}
}

// TestCapacityRecommendationsMySQL 验证授权数据库查询、实际数据源请求及容量建议的业务链路。
func TestCapacityRecommendationsMySQL(t *testing.T) {
	dsn := os.Getenv("KUBE_ADMIN_TEST_MYSQL")
	if dsn == "" {
		t.Skip("未提供独立 MySQL 测试实例")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	end := time.Now().UTC()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		if r.URL.Path != "/api/v1/query_range" || !strings.Contains(query, `cluster="test-cluster"`) || !strings.Contains(query, `namespace="default"`) {
			t.Errorf("数据源查询未限定目标集群和命名空间: %s", query)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		value := "300"
		if strings.Contains(query, "memory_working_set") {
			value = strconv.Itoa(100 * 1024 * 1024)
		}
		samples := make([][]any, 0, 97)
		for i := range 97 {
			samples = append(samples, []any{end.Add(-time.Duration(i) * 15 * time.Minute).Unix(), value})
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "matrix", "result": []map[string]any{{"metric": map[string]string{"namespace": "default", "pod": "example-pod"}, "values": samples}}}}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	endpoint := os.Getenv("KUBE_TEST_PROMETHEUS")
	realPrometheus := endpoint != ""
	if !realPrometheus {
		endpoint = server.URL
	}
	for _, fixture := range []struct {
		table string
		row   map[string]any
	}{
		{"cluster_info", map[string]any{"id": 199, "tenant_id": 21, "project_id": 42, "code": "capacity-test", "name": "Capacity Test", "auth_type": 2, "status": 1}},
		{"cluster_data_source", map[string]any{"tenant_id": 21, "cluster_id": 199, "name": "Prometheus", "source_type": 1, "status": 1, "endpoint": endpoint, "cluster_scope_type": 2, "cluster_label": "cluster", "cluster_label_value": "test-cluster"}},
		{"resource_info", map[string]any{"id": 1991, "tenant_id": 21, "cluster_id": 199, "uid": "example-workload", "namespace": "default", "name": "example", "api_group": "apps", "api_version": "v1", "api_resource": "deployments", "kind": "Deployment", "category": 3, "observed_at": end}},
		{"resource_info", map[string]any{"id": 1992, "tenant_id": 21, "cluster_id": 199, "uid": "example-pod", "namespace": "default", "name": "example-pod", "api_group": "", "api_version": "v1", "api_resource": "pods", "kind": "Pod", "category": 3, "observed_at": end, "object_created_at": end.Add(-25 * time.Hour), "summary": `{"phase":"Running","ancestor_uids":["example-workload"],"cpu_requested_millicores":1000,"memory_requested_bytes":524288000}`}},
	} {
		err = db.Table(fixture.table).Create(fixture.row).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	repos, _ := testutil.NewRepositories(t, db)
	status := NewClusterStatusCase(&biz.BaseCase{}, repos.ClusterCredential, repos.ClusterDataSource, repos.ClusterInfo, repos.ClusterStatus, repos.ResourceInfo)
	identity := &authdata.UserTokenPayload{UserId: 100, TenantId: 21, TenantCode: "test", RoleCode: "test", TenantProjects: []authdata.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	ctx := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	var response *adminv1.GetCapacityRecommendationsResponse
	response, err = status.GetCapacityRecommendations(ctx, &adminv1.GetCapacityRecommendationsRequest{ClusterId: "199", Namespace: "default"})
	if err != nil || !response.Configured || !response.Available || len(response.Items) != 2 {
		t.Fatalf("容量建议查询失败: %v, %v", response, err)
	}
	var suggested int
	suggested, err = strconv.Atoi(response.Items[0].SuggestedRequest)
	if err != nil || suggested < 390 || suggested > 391 {
		t.Fatalf("CPU 容量建议错误: %v, %v", suggested, err)
	}
	if realPrometheus {
		metricCase := app.NewMetricsCase(&biz.BaseCase{}, repos.ClusterCredential, repos.ClusterDataSource, repos.ClusterInfo, repos.ResourceInfo, app.NewResourceInfoCase(&biz.BaseCase{}, repos.ClusterInfo, repos.ResourceInfo, nil))
		for _, id := range []string{"", "1991", "1992"} {
			var trend *appv1.GetMetricTrendResponse
			trend, err = metricCase.GetMetricTrend(ctx, &appv1.GetMetricTrendRequest{ClusterId: "199", ResourceId: id, Hours: 1})
			if err != nil || len(trend.GetSeries()) != 2 {
				t.Fatalf("真实 Prometheus 指标查询失败: %v, %v", id, err)
			}
			for _, series := range trend.Series {
				if series.ClusterId != "199" || len(series.Points) < 50 {
					t.Fatalf("真实指标样本不完整: %v", series.Metric)
				}
				for _, point := range series.Points {
					if point.Value <= 0 || point.Value > 35 {
						t.Fatalf("真实指标值超出测试集群范围: %v", point.Value)
					}
				}
			}
		}
	}
	identity.TenantProjects = []authdata.TenantProjectScope{{TenantId: 22, ProjectId: []int64{42}}}
	ctx = engine.ContextWithAuthClaims(context.Background(), identity.MakeAuthClaims())
	if _, err = status.GetCapacityRecommendations(ctx, &adminv1.GetCapacityRecommendationsRequest{ClusterId: "199"}); err == nil {
		t.Fatal("其他租户不应查询目标集群的容量建议")
	}
}
