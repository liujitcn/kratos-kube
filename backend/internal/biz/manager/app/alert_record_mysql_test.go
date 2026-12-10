package app

import (
	"os"
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/testutil"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// TestAlertRecordMySQL 验证告警筛选、详情关联资源及项目授权隔离。
func TestAlertRecordMySQL(t *testing.T) {
	dsn := os.Getenv("KUBE_APP_TEST_MYSQL")
	if dsn == "" {
		t.Skip("未配置独立移动端 MySQL 测试数据库")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("cluster_info").Create([]map[string]any{
		{"id": 1, "tenant_id": 21, "project_id": 42, "code": "visible", "name": "已授权集群", "auth_type": 2, "status": 1},
		{"id": 2, "tenant_id": 21, "project_id": 43, "code": "hidden", "name": "未授权集群", "auth_type": 2, "status": 1},
	}).Error
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	err = db.Table("alert_record").Create([]map[string]any{
		{"id": 1, "tenant_id": 21, "cluster_id": 1, "rule_id": 1, "rule_name": "健康检查", "fingerprint": "1", "active_key": 1, "resource_id": 123, "resource_uid": "pod-uid", "severity": 3, "title": "严重告警", "message": "异常", "status": 2, "first_observed_at": now, "last_observed_at": now, "fired_at": now},
		{"id": 2, "tenant_id": 21, "cluster_id": 1, "rule_id": 1, "rule_name": "健康检查", "fingerprint": "2", "resource_uid": "", "active_key": nil, "severity": 2, "title": "已恢复告警", "message": "恢复", "status": 3, "first_observed_at": now, "last_observed_at": now, "fired_at": now, "closed_at": now},
		{"id": 3, "tenant_id": 21, "cluster_id": 2, "rule_id": 1, "rule_name": "健康检查", "fingerprint": "3", "resource_uid": "", "active_key": 1, "severity": 3, "title": "其他项目告警", "message": "异常", "status": 2, "first_observed_at": now, "last_observed_at": now, "fired_at": now},
	}).Error
	if err != nil {
		t.Fatal(err)
	}
	identity := &authdata.UserTokenPayload{UserId: 100, TenantId: 21, TenantCode: "test", RoleCode: "test", TenantProjects: []authdata.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	ctx := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	err = db.Table("resource_info").Create([]map[string]any{
		{"tenant_id": 21, "cluster_id": 1, "api_version": "v1", "api_resource": "nodes", "kind": "Node", "name": "node-visible", "uid": "node-visible", "category": 2, "health_status": 3, "summary": `{"ready":true,"schedulable":false,"pod_count":0,"pod_capacity":100,"abnormal_conditions":["MemoryPressure"]}`, "observed_at": now},
		{"tenant_id": 21, "cluster_id": 2, "api_version": "v1", "api_resource": "nodes", "kind": "Node", "name": "node-invisible", "uid": "node-invisible", "category": 2, "health_status": 1, "summary": `{"ready":true}`, "observed_at": now},
	}).Error
	if err != nil {
		t.Fatal(err)
	}
	repos, _ := testutil.NewRepositories(t, db)
	nodes := NewResourceInfoCase(&biz.BaseCase{}, repos.ClusterInfo, repos.ResourceInfo, nil)
	var nodeRows *appv1.ListResourceResponse
	nodeRows, err = nodes.ListResource(ctx, &appv1.ListResourceRequest{View: "nodes"})
	if err != nil || nodeRows.GetTotal() != 1 {
		t.Fatalf("节点项目权限查询失败: %v, %v", nodeRows, err)
	}
	node := nodeRows.Resources[0]
	if node.GetNodeReady() != "true" || node.GetNodeSchedulable() != "false" || node.GetNodePodCount() != "0" || node.GetNodePodCapacity() != "100" || node.GetNodeAbnormalConditions() != `["MemoryPressure"]` {
		t.Fatalf("节点摘要投影失败: %v", node)
	}
	err = db.Table("resource_info").Create(map[string]any{"tenant_id": 21, "cluster_id": 1, "api_group": "apps", "api_version": "v1", "api_resource": "daemonsets", "kind": "DaemonSet", "namespace": "production", "name": "daemon", "uid": "daemon-visible", "category": 3, "health_status": 2, "summary": `{"desired_replicas":3,"ready_replicas":0,"available_replicas":0,"updated_replicas":1,"restart_count":3}`, "observed_at": now}).Error
	if err != nil {
		t.Fatal(err)
	}
	var workloads *appv1.ListResourceResponse
	workloads, err = nodes.ListResource(ctx, &appv1.ListResourceRequest{View: "workloads"})
	if err != nil || workloads.GetTotal() != 1 {
		t.Fatalf("移动端工作负载查询失败: %v, %v", workloads, err)
	}
	workload := workloads.GetResources()[0]
	if workload.GetDesiredReplicas() != "3" || workload.GetReadyReplicas() != "0" || workload.GetAvailableReplicas() != "0" || workload.GetUpdatedReplicas() != "1" || workload.GetRestartCount() != "3" {
		t.Fatalf("移动端工作负载摘要字段不符: %v", workload)
	}
	err = db.Table("resource_info").Create(map[string]any{"tenant_id": 21, "cluster_id": 1, "api_group": "helm.storage", "api_version": "v1", "api_resource": "releases", "kind": "HelmRelease", "namespace": "production", "name": "demo", "uid": "helm-demo", "category": 8, "health_status": 1, "summary": `{"chart_name":"nginx","chart_version":"15.2.0","app_version":"1.25.3","revision":"2"}`, "observed_at": now}).Error
	if err != nil {
		t.Fatal(err)
	}
	var releases *appv1.ListResourceResponse
	releases, err = nodes.ListResource(ctx, &appv1.ListResourceRequest{View: "helm"})
	if err != nil || releases.GetTotal() != 1 {
		t.Fatalf("移动端 Helm 发布查询失败: %v, %v", releases, err)
	}
	published := releases.GetResources()[0]
	if published.GetChartName() != "nginx" || published.GetChartVersion() != "15.2.0" || published.GetAppVersion() != "1.25.3" || published.GetRevision() != "2" {
		t.Fatalf("移动端 Helm 发布版本投影错误: %v", published)
	}
	metricCase := NewMetricsCase(&biz.BaseCase{}, repos.ClusterCredential, repos.ClusterDataSource, repos.ClusterInfo, repos.ResourceInfo, nodes)
	var trend *appv1.GetMetricTrendResponse
	trend, err = metricCase.GetMetricTrend(ctx, &appv1.GetMetricTrendRequest{ResourceId: node.Id, Hours: 1})
	if err != nil || len(trend.GetSeries()) != 0 {
		t.Fatalf("未配置指标数据源的节点趋势查询失败: %v, %v", trend, err)
	}
	clusters := NewClusterInfoCase(&biz.BaseCase{}, repos.ClusterInfo, repos.ClusterStatus)
	var overview *appv1.ListClusterResponse
	overview, err = clusters.ListCluster(ctx, &appv1.ListClusterRequest{})
	if err != nil || len(overview.GetClusters()) != 1 || overview.GetClusters()[0].GetReadyNodeCount() != 1 {
		t.Fatalf("就绪节点统计失败: %v, %v", overview, err)
	}
	alerts := NewAlertRecordCase(&biz.BaseCase{}, repos.AlertRecord, repos.ClusterInfo)
	var result *appv1.ListAlertResponse
	result, err = alerts.ListAlert(ctx, &appv1.ListAlertRequest{View: "active_alerts", Severity: new(commonv1.Severity_SEVERITY_CRITICAL)})
	if err != nil || result.GetTotal() != 1 || result.GetAlerts()[0].GetResourceId() != "123" {
		t.Fatalf("活动告警查询结果无效: %v, %v", result, err)
	}
	result, err = alerts.ListAlert(ctx, &appv1.ListAlertRequest{View: "history_alerts", Severity: new(commonv1.Severity_SEVERITY_WARNING)})
	if err != nil || result.GetTotal() != 1 || result.GetAlerts()[0].GetId() != "2" {
		t.Fatalf("历史告警查询结果无效: %v, %v", result, err)
	}
	_, err = alerts.GetAlert(ctx, &appv1.GetAlertRequest{View: "alerts", Id: "3"})
	if err == nil {
		t.Fatal("其他项目的告警详情不应可见")
	}
	err = db.Table("cluster_info").Where("id IN ?", []int64{1, 2}).Updates(map[string]any{"status": 2, "deleted_at": now.UnixMilli()}).Error
	if err != nil {
		t.Fatal(err)
	}
	result, err = alerts.ListAlert(ctx, &appv1.ListAlertRequest{View: "history_alerts"})
	if err != nil || result.GetTotal() != 1 || result.GetAlerts()[0].GetId() != "2" {
		t.Fatalf("历史告警必须仍在授权范围内查询: %v, %v", result, err)
	}
	_, err = alerts.GetAlert(ctx, &appv1.GetAlertRequest{View: "alerts", Id: "3"})
	if err == nil {
		t.Fatal("退役集群历史告警仍需隔离项目")
	}
	result, err = alerts.ListAlert(ctx, &appv1.ListAlertRequest{View: "active_alerts"})
	if err != nil || result.GetTotal() != 0 {
		t.Fatalf("退役集群不得展示为活动告警: %v, %v", result, err)
	}
	nodeRows, err = nodes.ListResource(ctx, &appv1.ListResourceRequest{View: "nodes"})
	if err != nil || nodeRows.GetTotal() != 0 {
		t.Fatalf("退役集群不得展示实时资源: %v, %v", nodeRows, err)
	}

}
