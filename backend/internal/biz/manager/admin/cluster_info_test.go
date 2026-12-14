package admin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	"github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/sdk"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/data/testutil"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// TestProjectPermission 验证访问声明限定到正确的租户和项目。
func TestProjectPermission(t *testing.T) {
	identity := &data.UserTokenPayload{UserId: 1, TenantId: 21, TenantProjects: []data.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}, {TenantId: 22, ProjectId: []int64{0}}}}
	for _, tc := range []struct {
		tenant, project int64
		want            bool
	}{{21, 42, true}, {21, 43, false}, {22, 99, true}, {23, 42, false}} {
		if got := projectAllowed(identity, tc.tenant, tc.project); got != tc.want {
			t.Errorf("租户 %d 项目 %d: %t", tc.tenant, tc.project, got)
		}
	}
	identity.TenantProjects = nil
	if projectAllowed(identity, 21, 42) {
		t.Fatal("空项目权限不可访问")
	}
}

type testCredentialKey struct{}

// Derive 为隔离测试提供固定测试密钥。
func (testCredentialKey) Derive(context.Context, string) ([]byte, error) {
	return make([]byte, 32), nil
}

// TestConfigMySQL 验证真实数据库中的凭据加密、集群归属及数据源 CRUD。
func TestConfigMySQL(t *testing.T) {
	dsn := os.Getenv("KUBE_ADMIN_TEST_MYSQL")
	if dsn == "" {
		t.Skip("未配置独立 MySQL 数据库")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sdk.Runtime.SetKey(testCredentialKey{})
	t.Cleanup(func() { sdk.Runtime.SetKey(nil) })
	identity := &data.UserTokenPayload{UserId: 100, TenantId: 21, TenantCode: "test", UserName: "test", RoleCode: "test", TenantProjects: []data.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	ctx := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	repos, platform := testutil.NewRepositories(t, db)
	credentials := NewClusterCredentialCase(&biz.BaseCase{}, repos.ClusterCredential, repos.ClusterDataSource, repos.ClusterInfo, repos.Tx, platform)
	raw := `apiVersion: v1
kind: Config
current-context: test
clusters:
- name: test
  cluster:
    server: https://example.invalid
contexts:
- name: test
  context:
    cluster: test
    user: test
users:
- name: test
  user:
    token: dummy
`
	credential, err := credentials.SaveClusterCredential(ctx, &adminv1.SaveClusterCredentialRequest{TenantId: "21", ProjectId: "42", Name: "test", CredentialType: 1, CredentialContentSecret: raw, Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	var stored models.ClusterCredential
	err = db.Where("id=?", credential.Id).Take(&stored).Error
	if err != nil || stored.SecretData == raw || stored.SecretData == "" {
		t.Fatal("凭据未加密", err)
	}
	clusters := NewClusterInfoCase(&biz.BaseCase{}, repos.AlertRecord, repos.ClusterCredential, repos.ClusterInfo, repos.ClusterStatus, repos.Tx, platform)
	var cluster *adminv1.ClusterInfo
	cluster, err = clusters.SaveClusterInfo(ctx, &adminv1.SaveClusterInfoRequest{TenantId: "21", ProjectId: "42", Code: "test", Name: "Test", AuthType: 1, CredentialId: credential.Id, EventRetentionDays: 30, ChangeRetentionDays: 30, Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	if cluster.ApiServer != "https://example.invalid" {
		t.Fatal("集群连接地址不正确")
	}
	var code, name string
	code, name, err = platform.GetProjectIdentity(ctx, 21, 42)
	if err != nil || cluster.Code != code || cluster.Name != name {
		t.Fatalf("集群基础信息与项目不一致: %v", err)
	}
	_, err = clusters.SaveClusterInfo(ctx, &adminv1.SaveClusterInfoRequest{TenantId: "21", ProjectId: "42", Code: "duplicate", Name: "Duplicate", AuthType: 1, CredentialId: credential.Id, EventRetentionDays: 30, ChangeRetentionDays: 30, Status: 1})
	if err == nil {
		t.Fatal("同一个项目不应允许重复登记集群")
	}
	err = db.Table("resource_info").Create(map[string]any{"tenant_id": 21, "cluster_id": cluster.Id, "api_version": "v1", "api_resource": "nodes", "kind": "Node", "name": "node", "uid": "node-ready", "category": 2, "health_status": 3, "summary": `{"ready":true,"schedulable":false}`, "observed_at": time.Now()}).Error
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("resource_collection").Create(map[string]any{"tenant_id": 21, "cluster_id": cluster.Id, "api_version": "v1", "api_resource": "nodes", "kind": "Node", "scope_type": 1, "status": 2}).Error
	if err != nil {
		t.Fatal(err)
	}
	var result *adminv1.PageClusterInfoResponse
	result, err = clusters.PageClusterInfo(ctx, &adminv1.PageClusterInfoRequest{})
	if err != nil || result.Total != 1 || result.ClusterInfos[0].Id != cluster.Id {
		t.Fatalf("集群列表异常: %v", err)
	}
	if len(result.GetOverviews()) != 1 || result.Overviews[0].GetReadyNodeCount() != 1 || result.Overviews[0].GetCollectionSyncedCount() != 1 {
		t.Fatal("集群分页汇总数据无效", result.Overviews)
	}
	err = db.Table("base_tenant_project").Where("id=? AND tenant_id=?", 42, 21).Update("status", 2).Error
	if err != nil {
		t.Fatal(err)
	}
	result, err = clusters.PageClusterInfo(ctx, &adminv1.PageClusterInfoRequest{})
	if err != nil || result.Total != 0 {
		t.Fatalf("停用的项目不应返回集群配置: %v", err)
	}
	err = db.Table("base_tenant_project").Where("id=? AND tenant_id=?", 42, 21).Update("status", 1).Error
	if err != nil {
		t.Fatal(err)
	}
	nodes := NewResourceInfoCase(&biz.BaseCase{}, repos.ClusterInfo, repos.ResourceInfo, nil)
	var nodeRows *adminv1.PageResourceInfoResponse
	nodeRows, err = nodes.PageResourceInfo(ctx, &adminv1.PageResourceInfoRequest{ClusterId: cluster.Id, NodeReady: "true", NodeSchedulable: "false"})
	if err != nil || nodeRows.GetTotal() != 1 {
		t.Fatalf("节点状态筛选失败: %v, %v", nodeRows, err)
	}
	nodeRows, err = nodes.PageResourceInfo(ctx, &adminv1.PageResourceInfoRequest{ClusterId: cluster.Id, NodeSchedulable: "true"})
	if err != nil || nodeRows.GetTotal() != 0 {
		t.Fatalf("节点调度条件未生效: %v, %v", nodeRows, err)
	}
	nowObserved := time.Now()
	err = db.Table("resource_info").Create([]map[string]any{
		{"tenant_id": 21, "cluster_id": cluster.Id, "api_version": "v1", "api_resource": "namespaces", "kind": "Namespace", "namespace": "", "name": "production", "uid": "namespace-production", "category": 1, "health_status": 1, "observed_at": nowObserved},
		{"tenant_id": 21, "cluster_id": cluster.Id, "api_version": "v1", "api_resource": "pods", "kind": "Pod", "namespace": "production", "name": "active-pod", "uid": "pod-active", "category": 3, "health_status": 1, "observed_at": nowObserved},
		{"tenant_id": 21, "cluster_id": cluster.Id, "api_version": "v1", "api_resource": "pods", "kind": "Pod", "namespace": "production", "name": "removed-pod", "uid": "pod-removed", "category": 3, "health_status": 6, "observed_at": nowObserved, "removed_at": nowObserved},
		{"tenant_id": 21, "cluster_id": cluster.Id, "api_version": "v1", "api_resource": "pods", "kind": "Pod", "namespace": "other", "name": "other-pod", "uid": "pod-other", "category": 3, "health_status": 1, "observed_at": nowObserved},
	}).Error
	if err != nil {
		t.Fatal(err)
	}
	var clusterOptions *adminv1.OptionClusterInfoResponse
	clusterOptions, err = clusters.OptionClusterInfo(ctx)
	if err != nil || len(clusterOptions.GetItems()) != 1 || clusterOptions.Items[0].Id != cluster.Id || clusterOptions.Items[0].Name != name || clusterOptions.Items[0].GetTenantId() != "21" || clusterOptions.Items[0].GetProjectId() != "42" {
		t.Fatalf("集群选项无效: %v, %v", clusterOptions, err)
	}
	var namespaceOptions *adminv1.OptionResourceNamespaceResponse
	namespaceOptions, err = nodes.OptionResourceNamespace(ctx, &adminv1.OptionResourceNamespaceRequest{ClusterId: cluster.Id})
	if err != nil || strings.Join(namespaceOptions.GetItems(), ",") != "other,production" {
		t.Fatalf("命名空间选项未去重或排序: %v, %v", namespaceOptions, err)
	}
	namespaceOptions, err = nodes.OptionResourceNamespace(ctx, &adminv1.OptionResourceNamespaceRequest{TenantId: new("21"), ProjectId: new("42")})
	if err != nil || strings.Join(namespaceOptions.GetItems(), ",") != "other,production" {
		t.Fatalf("租户项目范围命名空间选项错误: %v, %v", namespaceOptions, err)
	}
	namespaceOptions, err = nodes.OptionResourceNamespace(ctx, &adminv1.OptionResourceNamespaceRequest{TenantId: new("21"), ProjectId: new("43")})
	if err != nil || len(namespaceOptions.GetItems()) != 0 {
		t.Fatalf("命名空间选项未隔离租户项目: %v, %v", namespaceOptions, err)
	}

	var namespaceID string
	err = db.Table("resource_info").Select("id").Where("uid = ?", "namespace-production").Scan(&namespaceID).Error
	if err != nil {
		t.Fatal(err)
	}
	var statistics *adminv1.GetNamespaceStatisticsResponse
	statistics, err = nodes.GetNamespaceStatistics(ctx, &adminv1.GetNamespaceStatisticsRequest{Id: namespaceID})
	if err != nil || len(statistics.GetItems()) != 1 || statistics.GetItems()[0].GetCount() != 1 || statistics.GetItems()[0].GetKind() != "Pod" {
		t.Fatalf("命名空间活动资源统计失败: %v, %v", statistics, err)
	}
	identity.TenantProjects = []data.TenantProjectScope{{TenantId: 21, ProjectId: []int64{43}}}
	other := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	_, err = nodes.GetNamespaceStatistics(other, &adminv1.GetNamespaceStatisticsRequest{Id: namespaceID})
	if err == nil {
		t.Fatal("跨项目命名空间统计未被拒绝")
	}
	result, err = clusters.PageClusterInfo(other, &adminv1.PageClusterInfoRequest{})
	if err != nil || result.Total != 0 {
		t.Fatal("项目范围未隔离", err)
	}
	clusterOptions, err = clusters.OptionClusterInfo(other)
	if err != nil || len(clusterOptions.GetItems()) != 0 {
		t.Fatalf("集群选项未隔离项目: %v, %v", clusterOptions, err)
	}
	namespaceOptions, err = nodes.OptionResourceNamespace(other, &adminv1.OptionResourceNamespaceRequest{ClusterId: cluster.Id})
	if err != nil || len(namespaceOptions.GetItems()) != 0 {
		t.Fatalf("命名空间选项未隔离项目: %v, %v", namespaceOptions, err)
	}

	rules := NewAlertRuleCase(&biz.BaseCase{}, repos.AlertRecord, repos.AlertRule, repos.ClusterInfo, repos.Tx, platform)
	actions := NewAlertActionCase(&biz.BaseCase{}, repos.AlertAction, repos.AlertRecord, repos.ClusterInfo, repos.Tx)
	records := NewAlertRecordCase(&biz.BaseCase{}, repos.AlertRecord, repos.ClusterInfo)
	request := &adminv1.SaveAlertRuleRequest{TenantId: "21", ProjectId: "42", ClusterId: cluster.Id, Code: "health", Name: "Health", SignalType: 1, Severity: 2, ConditionConfig: `{"version":1,"kind":"Pod","health_statuses":[4]}`, IntervalSeconds: 60, Status: 1}
	var rule *adminv1.AlertRule
	rule, err = rules.SaveAlertRule(ctx, request)
	if err != nil || rule.Namespace != nil {
		t.Fatalf("创建告警规则失败: %v", err)
	}
	request.Id = rule.Id
	request.Namespace = new("")
	rule, err = rules.SaveAlertRule(ctx, request)
	if err != nil || rule.Namespace == nil || *rule.Namespace != "" {
		t.Fatalf("集群级命名空间没有保留: %v", err)
	}
	now := time.Now()
	row := map[string]any{"tenant_id": 21, "cluster_id": cluster.Id, "rule_id": rule.Id, "rule_name": "Health", "fingerprint": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "active_key": 1, "severity": 2, "title": "Health", "message": "", "status": 2, "first_observed_at": now, "last_observed_at": now, "fired_at": now}
	err = db.Table("alert_record").Create(&row).Error
	if err != nil {
		t.Fatal(err)
	}
	alertID := fmt.Sprint(row["@id"])
	_, err = actions.CreateAlertAction(other, &adminv1.CreateAlertActionRequest{AlertId: alertID, ActionType: 1})
	if err == nil {
		t.Fatal("跨项目告警处理未被拒绝")
	}
	_, err = actions.CreateAlertAction(ctx, &adminv1.CreateAlertActionRequest{AlertId: alertID, ActionType: 1})
	if err != nil {
		t.Fatal(err)
	}
	var record *adminv1.AlertRecord
	record, err = records.GetAlertRecord(ctx, &adminv1.GetAlertRecordRequest{Id: alertID})
	if err != nil || record.AcknowledgedBy != "100" || record.Status != 2 {
		t.Fatalf("确认未保持独立的告警状态: %v", err)
	}
	_, err = actions.CreateAlertAction(ctx, &adminv1.CreateAlertActionRequest{AlertId: alertID, ActionType: 2})
	if err != nil {
		t.Fatal(err)
	}
	_, err = actions.CreateAlertAction(ctx, &adminv1.CreateAlertActionRequest{AlertId: alertID, ActionType: 3, Remark: "确认测试"})
	if err != nil {
		t.Fatal(err)
	}
	var history *adminv1.PageAlertActionResponse
	history, err = actions.PageAlertAction(ctx, &adminv1.PageAlertActionRequest{AlertId: alertID})
	if err != nil || history.Total != 3 {
		t.Fatalf("处理记录数量错误: %v", err)
	}
	request.Status = 2
	_, err = rules.SaveAlertRule(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	record, err = records.GetAlertRecord(ctx, &adminv1.GetAlertRecordRequest{Id: alertID})
	if err != nil || record.Status != 4 || record.ActiveKey != 0 || record.ClosedAt == "" {
		t.Fatalf("规则停用后告警没有终止: %v", err)
	}
	_, err = rules.DeleteAlertRule(ctx, &adminv1.DeleteAlertRuleRequest{Id: rule.Id})
	if err != nil {
		t.Fatal(err)
	}
	sources := NewClusterDataSourceCase(&biz.BaseCase{}, repos.ClusterCredential, repos.ClusterDataSource, repos.ClusterInfo, repos.Tx, platform)
	var source *adminv1.ClusterDataSource
	source, err = sources.SaveClusterDataSource(ctx, &adminv1.SaveClusterDataSourceRequest{ClusterId: cluster.Id, Name: "metrics", SourceType: 1, Endpoint: "http://example.invalid:9090", ClusterScopeType: 1, Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	if source.ClusterId != cluster.Id {
		t.Fatal("数据源归属错误")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, writeErr := w.Write([]byte(`{"code":200,"data":[{"one":{"properties":{"cluster":"test","namespace":"production"},"cpuCost":4,"ramCost":6},"other":{"properties":{"cluster":"hidden","namespace":"production"},"cpuCost":99}}]}`))
		if writeErr != nil {
			t.Error(writeErr)
		}
	}))
	defer server.Close()
	var costSource *adminv1.ClusterDataSource
	costSource, err = sources.SaveClusterDataSource(ctx, &adminv1.SaveClusterDataSourceRequest{ClusterId: cluster.Id, Name: "opencost", SourceType: 2, Endpoint: server.URL, ClusterScopeType: 2, ClusterLabel: "cluster", ClusterLabelValue: "test", Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	costRequest := &adminv1.QueryClusterCostRequest{StartTime: now.Add(-time.Hour).Format(time.RFC3339), EndTime: now.Format(time.RFC3339)}
	var costResponse *adminv1.QueryClusterCostResponse
	costResponse, err = sources.QueryClusterCost(ctx, costRequest)
	if err != nil || len(costResponse.Sources) != 1 || len(costResponse.Items) != 1 || costResponse.Items[0].Total != 10 || costResponse.Items[0].ClusterId != cluster.Id {
		t.Fatalf("成本查询结果异常: %v, %v", costResponse, err)
	}
	costResponse, err = sources.QueryClusterCost(other, costRequest)
	if err != nil || len(costResponse.Sources) != 0 || len(costResponse.Items) != 0 {
		t.Fatalf("成本查询未隔离项目: %v, %v", costResponse, err)
	}
	_, err = sources.DeleteClusterDataSource(ctx, &adminv1.DeleteClusterDataSourceRequest{Id: costSource.Id})
	if err != nil {
		t.Fatal(err)
	}
	_, err = credentials.DeleteClusterCredential(ctx, &adminv1.DeleteClusterCredentialRequest{Id: credential.Id})
	if err == nil {
		t.Fatal("仍在引用的凭据不应被删除")
	}
	_, err = sources.DeleteClusterDataSource(ctx, &adminv1.DeleteClusterDataSourceRequest{Id: source.Id})
	if err != nil {
		t.Fatal(err)
	}
	// 旧资源版本的请求必须保留失败审计及幂等记录，禁止向集群提交。
	resource := map[string]any{"tenant_id": 21, "cluster_id": cluster.Id, "api_group": "apps", "api_version": "v1", "api_resource": "deployments", "kind": "Deployment", "namespace": "demo", "name": "web", "uid": "op-example", "resource_version": "new", "category": 3, "health_status": 1, "observed_at": now}
	err = db.Table("resource_info").Create(&resource).Error
	if err != nil {
		t.Fatal(err)
	}
	operations := NewOperationRecordCase(&biz.BaseCase{}, repos.ClusterInfo, repos.OperationRecord, repos.ResourceInfo, platform, nil)
	operationRequest := &adminv1.RunWorkloadOperationRequest{OperationKey: "test-key", ResourceId: fmt.Sprint(resource["@id"]), ExpectedVersion: "old", Action: "restart"}
	var operation *adminv1.OperationRecord
	operation, err = operations.RunWorkloadOperation(ctx, operationRequest)
	if err != nil || operation.Status != 4 {
		t.Fatalf("过期版本应记录失败: %v, %v", operation, err)
	}
	if db.Migrator().HasTable("base_operation_log") {
		err = db.Table("operation_record").Where("id=?", operation.Id).Updates(map[string]any{"request_id": "kube-audit-test", "trace_id": "kube-audit-trace"}).Error
		if err != nil {
			t.Fatal(err)
		}
		for _, actor := range []int64{100, 101} {
			err = db.Table("base_operation_log").Create(map[string]any{"id": actor, "tenant_id": 21, "tenant_code": "test", "user_id": actor, "request_id": "kube-audit-test", "trace_id": "kube-audit-trace", "resource_type": "operation_record", "action": 1, "result": 1, "occurred_at": nowObserved, "created_at": nowObserved}).Error
			if err != nil {
				t.Fatal(err)
			}
		}
		operation, err = operations.GetOperationRecord(ctx, &adminv1.GetOperationRecordRequest{Id: operation.Id})
		if err != nil || operation.OperationLogId != "100" {
			t.Fatalf("底座操作日志关联错误: %v, %v", operation, err)
		}
	}

	var repeated *adminv1.OperationRecord
	repeated, err = operations.RunWorkloadOperation(ctx, operationRequest)
	if err != nil || repeated.Id != operation.Id {
		t.Fatalf("幂等执行记录错误: %v, %v", repeated, err)
	}
	operationRequest.Action = "scale"
	operationRequest.Replicas = new(int32(2))
	_, err = operations.RunWorkloadOperation(ctx, operationRequest)
	if err == nil {
		t.Fatal("幂等标识冲突必须拒绝")
	}
	// 停用集群的创建请求也应保存失败审计，避免重试触发新的部署。
	err = db.Table("cluster_info").Where("id=?", cluster.Id).Update("status", 2).Error
	if err != nil {
		t.Fatal(err)
	}
	manifestRequest := &adminv1.CreateManifestRequest{OperationKey: "manifest-key", ClusterId: cluster.Id, Namespace: "demo", ManifestContentSecret: "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: demo\ndata:\n  key: private-content\n"}
	operation, err = operations.CreateManifest(ctx, manifestRequest)
	if err != nil || operation.Status != 4 || operation.Action != "create" || operation.Kind != "ConfigMap" {
		t.Fatalf("创建失败审计错误: %v, %v", operation, err)
	}
	if strings.Contains(operation.Params, "private-content") || !strings.Contains(operation.Params, "manifest_hash") {
		t.Fatal("清单审计必须仅保存摘要")
	}
	repeated, err = operations.CreateManifest(ctx, manifestRequest)
	if err != nil || repeated.Id != operation.Id {
		t.Fatalf("清单创建重试未复用审计: %v, %v", repeated, err)
	}
	_, err = operations.CreateManifest(other, manifestRequest)
	if err == nil {
		t.Fatal("未授权项目不能创建资源")
	}
	manifestRequest.ManifestContentSecret += "  new: value\n"
	_, err = operations.CreateManifest(ctx, manifestRequest)
	if err == nil {
		t.Fatal("同一幂等标识不能提交不同清单")
	}
	// 退役集群仍保留历史告警、处理记录与操作审计。
	retiringAlert := map[string]any{"tenant_id": 21, "cluster_id": cluster.Id, "rule_id": rule.Id, "rule_name": "Health", "fingerprint": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "active_key": 1, "severity": 2, "title": "Health", "message": "", "status": 2, "first_observed_at": now, "last_observed_at": now, "fired_at": now}
	err = db.Table("alert_record").Create(&retiringAlert).Error
	if err != nil {
		t.Fatal(err)
	}
	_, err = clusters.DeleteClusterInfo(ctx, &adminv1.DeleteClusterInfoRequest{Id: cluster.Id})
	if err != nil {
		t.Fatal(err)
	}
	clusterOptions, err = clusters.OptionClusterInfo(ctx)
	if err != nil || len(clusterOptions.GetItems()) != 1 || clusterOptions.Items[0].Id != cluster.Id {
		t.Fatalf("退役集群选项丢失: %v, %v", clusterOptions, err)
	}
	namespaceOptions, err = nodes.OptionResourceNamespace(ctx, &adminv1.OptionResourceNamespaceRequest{ClusterId: cluster.Id})
	if err != nil || strings.Join(namespaceOptions.GetItems(), ",") != "demo,other,production" {
		t.Fatalf("退役集群命名空间选项丢失: %v, %v", namespaceOptions, err)
	}

	record, err = records.GetAlertRecord(ctx, &adminv1.GetAlertRecordRequest{Id: fmt.Sprint(retiringAlert["@id"])})
	if err != nil || record.Status != 4 || record.ActiveKey != 0 || record.ClosedAt == "" {
		t.Fatalf("集群退役后活动告警未终止或历史不可查询: %v, %v", record, err)
	}
	history, err = actions.PageAlertAction(ctx, &adminv1.PageAlertActionRequest{AlertId: alertID})
	if err != nil || history.Total != 3 {
		t.Fatalf("退役集群处理历史丢失: %v, %v", history, err)
	}
	repeated, err = operations.GetOperationRecord(ctx, &adminv1.GetOperationRecordRequest{Id: operation.Id})
	if err != nil || repeated.Id != operation.Id {
		t.Fatalf("退役集群审计记录丢失: %v, %v", repeated, err)
	}
	_, err = operations.GetOperationRecord(other, &adminv1.GetOperationRecordRequest{Id: operation.Id})
	if err == nil {
		t.Fatal("历史操作审计必须维持项目隔离")
	}
	_, err = credentials.DeleteClusterCredential(ctx, &adminv1.DeleteClusterCredentialRequest{Id: credential.Id})
	if err != nil {
		t.Fatal(err)
	}
}
