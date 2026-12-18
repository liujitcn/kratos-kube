package task

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liujitcn/kube-kit/inventory"
	"gorm.io/driver/mysql"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
)

// TestMonitorProjectionMySQL 验证实际 MySQL 投影更新、变更幂等及告警恢复。
func TestMonitorProjectionMySQL(t *testing.T) {
	dsn := os.Getenv("KUBE_TEST_MYSQL")
	if dsn == "" {
		t.Skip("未提供独立 MySQL 测试实例")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	task := &MonitorTask{db: db}
	cluster := clusterRecord{ID: 1, TenantID: 1, ProjectID: 1}
	err = db.Table("cluster_info").Create(map[string]any{"id": cluster.ID, "tenant_id": cluster.TenantID, "project_id": cluster.ProjectID, "code": "test", "name": "监控测试", "auth_type": 2, "status": 1}).Error
	if err != nil {
		t.Fatal(err)
	}
	obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "test", "uid": "uid-test", "resourceVersion": "1", "creationTimestamp": "2026-12-08T01:00:00Z", "labels": map[string]any{"app.kubernetes.io/name": "sample", "app.kubernetes.io/instance": "production", "unapproved": "do-not-collect"}}, "status": map[string]any{"phase": "Active"}}}
	selection := inventory.Selection{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}, Kind: "Namespace"}}
	collection := inventory.Collection{Selection: selection, Items: []*unstructured.Unstructured{obj}, ResourceVersion: "1"}
	now := time.Now().UTC().Truncate(time.Millisecond)
	var state int
	state, err = task.saveCollection(t.Context(), cluster, collection, resourceObservation{}, now)
	if err != nil || state != 1 {
		t.Fatalf("初次采集失败 %v, %d", err, state)
	}
	var metadata struct {
		Labels          string
		AppName         string
		ObjectCreatedAt time.Time
	}
	err = db.Table("resource_info").Select("labels, app_name, object_created_at").Where("uid=?", "uid-test").Take(&metadata).Error
	if err != nil || metadata.AppName != "sample" || !strings.Contains(metadata.Labels, "production") || strings.Contains(metadata.Labels, "do-not-collect") || metadata.ObjectCreatedAt.UTC().Format(time.RFC3339) != "2026-12-08T01:00:00Z" {
		t.Fatalf("资源元数据投影错误: %+v, %v", metadata, err)
	}
	obj.SetResourceVersion("2")
	obj.Object["status"] = map[string]any{"phase": "Terminating"}
	collection.ResourceVersion = "2"
	state, err = task.saveCollection(t.Context(), cluster, collection, resourceObservation{}, now.Add(time.Second))
	if err != nil || state != 1 {
		t.Fatalf("更新采集失败 %v, %d", err, state)
	}
	var row alertObservation
	err = db.Table("resource_info").Where("uid=?", "uid-test").Take(&row).Error
	if err != nil || row.ID == 0 {
		t.Fatalf("资源投影不存在 %v", err)
	}
	var count int64
	err = db.Table("resource_change").Where("resource_uid=?", "uid-test").Count(&count).Error
	if err != nil || count != 2 {
		t.Fatalf("变更记录数量错误 %v, %d", err, count)
	}
	var change struct {
		ChangedFields  string
		FieldDiffs     string
		ChangeCategory int
	}
	err = db.Table("resource_change").Where("resource_uid=? AND change_type=2", "uid-test").Select("changed_fields, field_diffs, change_category").Take(&change).Error
	if err != nil || !strings.Contains(change.ChangedFields, "status.phase") || !strings.Contains(change.FieldDiffs, "Active") || !strings.Contains(change.FieldDiffs, "Terminating") || change.ChangeCategory != 3 {
		t.Fatalf("未记录变更字段及前后值 %+v, %v", change, err)
	}
	err = db.Table("alert_rule").Create(map[string]any{"id": 1, "tenant_id": cluster.TenantID, "project_id": cluster.ProjectID, "code": "test", "name": "test", "signal_type": 1, "severity": 2, "condition_config": `{"version":1,"kind":"Namespace","health_statuses":[6]}`, "duration_seconds": 0, "interval_seconds": 1, "status": 1}).Error
	if err != nil {
		t.Fatal(err)
	}
	var rule alertRule
	err = db.Table("alert_rule").Where("id=1").Take(&rule).Error
	if err != nil {
		t.Fatal(err)
	}
	var alertID int64
	alertID, err = task.applyAlert(t.Context(), cluster, rule, row, true, now)
	if err != nil || alertID == 0 {
		t.Fatalf("告警未触发 %v", err)
	}
	alertID, err = task.applyAlert(t.Context(), cluster, rule, row, false, now.Add(2*time.Second))
	if err != nil || alertID != 0 {
		t.Fatalf("告警恢复失败 %v", err)
	}
	var status int
	err = db.Table("alert_record").Where("resource_uid=?", "uid-test").Select("status").Scan(&status).Error
	if err != nil || status != 3 {
		t.Fatalf("告警恢复状态错误 %v, %d", err, status)
	}
	collection.Items = nil
	_, err = task.saveCollection(t.Context(), cluster, collection, resourceObservation{}, now.Add(3*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("resource_change").Where("resource_uid=? AND change_type=3", "uid-test").Count(&count).Error
	if err != nil || count != 1 {
		t.Fatalf("删除观测记录错误 %d, %v", count, err)
	}
	cluster.EventRetentionDays = 3
	cluster.ChangeRetentionDays = 7
	old := now.AddDate(0, 0, -8)
	err = db.Table("resource_change").Where("resource_uid=? AND change_type=4", "uid-test").Update("observed_at", old).Error
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("resource_event").Create([]map[string]any{
		{"tenant_id": 1, "cluster_id": 1, "event_uid": "old", "event_type": 1, "message": "", "first_occurred_at": old, "last_occurred_at": old, "observed_at": now},
		{"tenant_id": 1, "cluster_id": 1, "event_uid": "recent", "event_type": 1, "message": "", "first_occurred_at": old, "last_occurred_at": now, "observed_at": now},
		{"tenant_id": 2, "cluster_id": 2, "event_uid": "other", "event_type": 1, "message": "", "first_occurred_at": old, "last_occurred_at": old, "observed_at": now},
	}).Error
	if err != nil {
		t.Fatal(err)
	}
	err = task.pruneHistory(t.Context(), cluster, now)
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("resource_event").Where("event_uid IN ?", []string{"recent", "other"}).Count(&count).Error
	if err != nil || count != 2 {
		t.Fatalf("保留期清理误删事件: %d, %v", count, err)
	}
	err = db.Table("resource_event").Where("event_uid=?", "old").Count(&count).Error
	if err != nil || count != 0 {
		t.Fatalf("过期事件未清理: %d, %v", count, err)
	}
	err = db.Table("resource_change").Where("resource_uid=?", "uid-test").Count(&count).Error
	if err != nil || count != 2 {
		t.Fatalf("过期变更清理错误: %d, %v", count, err)
	}

}

// TestResourceWatchMySQL 验证增量事件、删除范围、版本围栏以及重复事件的幂等性。
func TestResourceWatchMySQL(t *testing.T) {
	dsn := os.Getenv("KUBE_TEST_MYSQL")
	if dsn == "" {
		t.Skip("未提供独立 MySQL 测试实例")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	monitor := &MonitorTask{db: db}
	cluster := clusterRecord{ID: 91, TenantID: 1, ProjectID: 1, AuthType: 2}
	err = db.Table("cluster_info").Create(map[string]any{"id": cluster.ID, "tenant_id": cluster.TenantID, "project_id": cluster.ProjectID, "code": "watch-test", "name": "监听测试", "auth_type": cluster.AuthType, "status": 1}).Error
	if err != nil {
		t.Fatal(err)
	}
	selection := monitorSelections[0]
	a := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "a", "uid": "watch-a", "resourceVersion": "initial-a"}, "status": map[string]any{"phase": "Active"}}}
	b := a.DeepCopy()
	b.SetUID("watch-b")
	b.SetName("b")
	now := time.Now().Truncate(time.Millisecond)
	_, err = monitor.saveCollection(t.Context(), cluster, inventory.Collection{Selection: selection, Items: []*unstructured.Unstructured{a, b}, ResourceVersion: "snapshot"}, resourceObservation{}, now)
	if err != nil {
		t.Fatal(err)
	}
	c := a.DeepCopy()
	c.SetUID("watch-c")
	c.SetName("c")
	c.SetResourceVersion("created")
	err = monitor.saveResourceWatchEvent(t.Context(), cluster, selection.Resource, selection.Namespace, watch.Added, c, resourceObservation{}, "snapshot", now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	a.SetResourceVersion("changed")
	a.Object["status"] = map[string]any{"phase": "Terminating"}
	err = monitor.saveResourceWatchEvent(t.Context(), cluster, selection.Resource, selection.Namespace, watch.Modified, a, resourceObservation{}, "created", now.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	err = monitor.saveResourceWatchEvent(t.Context(), cluster, selection.Resource, selection.Namespace, watch.Modified, a, resourceObservation{}, "changed", now.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	var resource alertObservation
	err = db.Table("resource_info").Where("cluster_id=? AND uid=?", cluster.ID, a.GetUID()).Take(&resource).Error
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("alert_rule").Create(map[string]any{"id": 91, "tenant_id": cluster.TenantID, "project_id": cluster.ProjectID, "code": "watch-alert", "name": "监听告警", "signal_type": 1, "severity": 2, "condition_config": `{"version":1,"kind":"Namespace","health_statuses":[1]}`, "duration_seconds": 0, "interval_seconds": 1, "status": 1}).Error
	if err != nil {
		t.Fatal(err)
	}
	var rule alertRule
	err = db.Table("alert_rule").Where("id=91").Take(&rule).Error
	if err != nil {
		t.Fatal(err)
	}
	var alertID int64
	alertID, err = monitor.applyAlert(t.Context(), cluster, rule, resource, true, now)
	if err != nil || alertID == 0 {
		t.Fatalf("未触发活动告警: %d, %v", alertID, err)
	}
	a.SetResourceVersion("deleted")
	err = monitor.saveResourceWatchEvent(t.Context(), cluster, selection.Resource, selection.Namespace, watch.Deleted, a, resourceObservation{}, "changed", now.Add(3*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	var alertStatus int
	err = db.Table("alert_record").Where("id=?", alertID).Select("status").Scan(&alertStatus).Error
	if err != nil || alertStatus != 4 {
		t.Fatalf("资源删除后仍有活动告警: %d, %v", alertStatus, err)
	}
	if monitor.saveResourceWatchEvent(t.Context(), cluster, selection.Resource, selection.Namespace, watch.Modified, b, resourceObservation{}, "snapshot", now.Add(4*time.Second)) == nil {
		t.Fatal("旧监听流不应覆盖已推进的版本")
	}
	var version string
	err = db.Table("resource_collection").Where("cluster_id=?", cluster.ID).Select("resource_version").Scan(&version).Error
	if err != nil || version != "deleted" {
		t.Fatalf("采集版本错误: %q, %v", version, err)
	}
	var count int64
	err = db.Table("resource_info").Where("cluster_id=? AND removed_at IS NULL", cluster.ID).Count(&count).Error
	if err != nil || count != 2 {
		t.Fatalf("增量删除影响了其他资源: %d, %v", count, err)
	}
	var changes []int
	err = db.Table("resource_change").Where("cluster_id=? AND resource_uid=?", cluster.ID, "watch-a").Order("id").Pluck("change_type", &changes).Error
	if err != nil || len(changes) != 3 || changes[0] != 4 || changes[1] != 2 || changes[2] != 3 {
		t.Fatalf("资源变更记录错误: %v, %v", changes, err)
	}
	err = db.Table("resource_change").Where("cluster_id=? AND resource_uid=? AND change_type=1", cluster.ID, "watch-c").Count(&count).Error
	if err != nil || count != 1 {
		t.Fatalf("未记录真实创建事件: %d, %v", count, err)
	}
	for _, item := range []struct {
		selection  inventory.Selection
		uid, owner string
	}{
		{monitorSelections[3], "watch-deployment", ""},
		{monitorSelections[6], "watch-replicaset", "watch-deployment"},
		{monitorSelections[2], "watch-pod", "watch-replicaset"},
	} {
		err = monitor.saveEmptyWatchResourceForTest(t, cluster, item.selection, item.uid, item.owner, now)
		if err != nil {
			t.Fatal(err)
		}
	}
	var ancestorsJSON string
	err = db.Table("resource_info").Where("cluster_id=? AND uid=?", cluster.ID, "watch-pod").Select("JSON_EXTRACT(summary,'$.ancestor_uids')").Scan(&ancestorsJSON).Error
	if err != nil {
		t.Fatal(err)
	}
	var ancestors []string
	err = json.Unmarshal([]byte(ancestorsJSON), &ancestors)
	if err != nil || !slices.Equal(ancestors, []string{"watch-replicaset", "watch-deployment"}) {
		t.Fatalf("新增 Pod 未关联控制器祖先: %v, %v", ancestors, err)
	}
}

// saveEmptyWatchResourceForTest 通过空 List 和后续创建事件模拟新控制器及 Pod。
func (s *MonitorTask) saveEmptyWatchResourceForTest(t *testing.T, cluster clusterRecord, selection inventory.Selection, uid, owner string, now time.Time) error {
	_, err := s.saveCollection(t.Context(), cluster, inventory.Collection{Selection: selection, ResourceVersion: "empty"}, resourceObservation{}, now)
	if err != nil {
		return err
	}
	obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": selection.Resource.GVR.GroupVersion().String(), "kind": selection.Resource.Kind, "metadata": map[string]any{"name": uid, "namespace": "default", "uid": uid, "resourceVersion": "created"}}}
	if owner != "" {
		obj.Object["metadata"].(map[string]any)["ownerReferences"] = []any{map[string]any{"uid": owner, "name": owner}}
	}
	return s.saveResourceWatchEvent(t.Context(), cluster, selection.Resource, selection.Namespace, watch.Added, obj, resourceObservation{}, "empty", now.Add(time.Second))
}

// TestMonitorTimeoutStatusMySQL 验证采集超时后仍可保存未知健康状态及失败原因。
func TestMonitorTimeoutStatusMySQL(t *testing.T) {
	dsn := os.Getenv("KUBE_TEST_MYSQL")
	if dsn == "" {
		t.Skip("未提供独立 MySQL 测试实例")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	monitor := &MonitorTask{db: db}
	cluster := clusterRecord{ID: 92, TenantID: 1, ProjectID: 1, AuthType: 1, CredentialID: 92}
	now := time.Now().UTC().Add(-time.Minute).Truncate(time.Millisecond)
	err = monitor.saveStatus(t.Context(), map[string]any{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "connection_status": 2, "health_status": 1, "last_synced_at": now})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithDeadline(t.Context(), now)
	defer cancel()
	if monitor.collect(ctx, cluster, nil) == nil {
		t.Fatal("超时采集应返回错误")
	}
	var row struct {
		HealthStatus int
		ErrorMessage string
		LastSyncedAt time.Time
	}
	err = db.Table("cluster_status").Where("cluster_id=?", cluster.ID).Take(&row).Error
	if err != nil || row.HealthStatus != 7 || !strings.Contains(row.ErrorMessage, "超时") || !row.LastSyncedAt.Equal(now) {
		t.Fatalf("采集失败状态或上次有效时间错误: %+v, %v", row, err)
	}
}

// TestMonitorAlertIsolationMySQL 验证事件采集失败不阻断健康规则，并能清理此前删除的资源告警。
func TestMonitorAlertIsolationMySQL(t *testing.T) {
	dsn := os.Getenv("KUBE_TEST_MYSQL")
	if dsn == "" {
		t.Skip("未提供独立 MySQL 测试实例")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	monitor := &MonitorTask{db: db}
	cluster := clusterRecord{ID: 93, TenantID: 1, ProjectID: 93, AuthType: 2}
	err = db.Table("cluster_info").Create(map[string]any{"id": cluster.ID, "tenant_id": cluster.TenantID, "project_id": cluster.ProjectID, "code": "alert-isolation", "name": "告警隔离", "auth_type": 2, "status": 1}).Error
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []map[string]any{
		{"id": 93, "tenant_id": cluster.TenantID, "project_id": cluster.ProjectID, "code": "event", "name": "事件告警", "signal_type": 2, "severity": 2, "condition_config": `{"version":1,"kind":"Namespace","event_reason":"Failed","window_seconds":60}`, "duration_seconds": 0, "interval_seconds": 1, "status": 1},
		{"id": 94, "tenant_id": cluster.TenantID, "project_id": cluster.ProjectID, "code": "health", "name": "健康告警", "signal_type": 1, "severity": 2, "condition_config": `{"version":1,"kind":"Namespace","health_statuses":[1]}`, "duration_seconds": 0, "interval_seconds": 1, "status": 1},
	} {
		err = db.Table("alert_rule").Create(rule).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "alert-test", "uid": "alert-test", "resourceVersion": "1"}, "status": map[string]any{"phase": "Active"}}}
	now := time.Now().UTC().Truncate(time.Millisecond)
	collection := inventory.Collection{Selection: monitorSelections[0], Items: []*unstructured.Unstructured{obj}, ResourceVersion: "1"}
	_, err = monitor.saveCollection(t.Context(), cluster, collection, resourceObservation{}, now)
	if err != nil {
		t.Fatal(err)
	}
	var observation alertObservation
	err = db.Table("resource_info").Where("cluster_id=? AND uid=?", cluster.ID, obj.GetUID()).Take(&observation).Error
	if err != nil {
		t.Fatal(err)
	}
	var eventRule alertRule
	err = db.Table("alert_rule").Where("id=93").Take(&eventRule).Error
	if err != nil {
		t.Fatal(err)
	}
	_, err = monitor.applyAlert(t.Context(), cluster, eventRule, observation, true, now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	err = monitor.evaluateAlerts(t.Context(), cluster, now, false)
	if err != nil {
		t.Fatal(err)
	}
	var count int64
	err = db.Table("alert_record").Where("cluster_id=? AND status=2 AND active_key=1", cluster.ID).Count(&count).Error
	if err != nil || count != 2 {
		t.Fatalf("事件告警应保留且健康规则应触发: %d, %v", count, err)
	}
	collection.Items = nil
	_, err = monitor.saveCollection(t.Context(), cluster, collection, resourceObservation{}, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	err = monitor.evaluateAlerts(t.Context(), cluster, now.Add(2*time.Second), false)
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("alert_record").Where("cluster_id=? AND status=4 AND active_key IS NULL", cluster.ID).Count(&count).Error
	if err != nil || count != 2 {
		t.Fatalf("应清理此前删除资源的活动告警: %d, %v", count, err)
	}
}

// TestMonitorPruneHistoryInsightSQLite 验证集群洞察、异常项历史和旧事实按保留策略分批清理。
func TestMonitorPruneHistoryInsightSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:monitor-retention-test?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`CREATE TABLE resource_event (id INTEGER PRIMARY KEY, tenant_id INTEGER, cluster_id INTEGER, last_occurred_at DATETIME)`,
		`CREATE TABLE resource_change (id INTEGER PRIMARY KEY, tenant_id INTEGER, cluster_id INTEGER, observed_at DATETIME)`,
		`CREATE TABLE traffic_edge_snapshot (id INTEGER PRIMARY KEY, tenant_id INTEGER, cluster_id INTEGER, window_end DATETIME)`,
		`CREATE TABLE vulnerability (id INTEGER PRIMARY KEY, tenant_id INTEGER, cluster_id INTEGER, scanned_at DATETIME)`,
		`CREATE TABLE delivery_drift (id INTEGER PRIMARY KEY, tenant_id INTEGER, cluster_id INTEGER, last_observed_at DATETIME)`,
		`CREATE TABLE issue_info (id INTEGER PRIMARY KEY, tenant_id INTEGER, cluster_id INTEGER, latest_evidence_id INTEGER)`,
		`CREATE TABLE issue_occurrence (id INTEGER PRIMARY KEY, issue_id INTEGER, created_at DATETIME)`,
		`CREATE TABLE issue_evidence (id INTEGER PRIMARY KEY, issue_id INTEGER, observed_at DATETIME)`,
		`CREATE TABLE issue_ack (id INTEGER PRIMARY KEY, issue_id INTEGER, ended_at DATETIME)`,
	} {
		if err = db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	cluster := clusterRecord{ID: 7, TenantID: 1, EventRetentionDays: 7, ChangeRetentionDays: 14}
	now := time.Date(2026, time.December, 17, 12, 0, 0, 0, time.UTC)
	old := now.AddDate(0, 0, -30)
	fresh := now.AddDate(0, 0, -1)
	for _, row := range []map[string]any{
		{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "last_occurred_at": old},
		{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "last_occurred_at": fresh},
	} {
		if err = db.Table("resource_event").Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []map[string]any{
		{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "observed_at": old},
		{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "observed_at": fresh},
	} {
		if err = db.Table("resource_change").Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tableColumn := range []struct{ table, column string }{
		{"traffic_edge_snapshot", "window_end"},
		{"vulnerability", "scanned_at"},
		{"delivery_drift", "last_observed_at"},
	} {
		if err = db.Table(tableColumn.table).Create(map[string]any{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, tableColumn.column: old}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err = db.Table("issue_info").Create(map[string]any{"id": 1, "tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "latest_evidence_id": 3}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Table("issue_occurrence").Create(map[string]any{"id": 1, "issue_id": 1, "created_at": old}).Error; err != nil {
		t.Fatal(err)
	}
	for _, evidence := range []map[string]any{{"id": 2, "issue_id": 1, "observed_at": old}, {"id": 3, "issue_id": 1, "observed_at": old}} {
		if err = db.Table("issue_evidence").Create(evidence).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, ack := range []map[string]any{{"id": 1, "issue_id": 1, "ended_at": old}, {"id": 2, "issue_id": 1, "ended_at": nil}} {
		if err = db.Table("issue_ack").Create(ack).Error; err != nil {
			t.Fatal(err)
		}
	}
	monitor := &MonitorTask{db: db}
	if err = monitor.pruneHistory(t.Context(), cluster, now); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		table string
		want  int64
	}{
		{"resource_event", 1}, {"resource_change", 1}, {"traffic_edge_snapshot", 0}, {"vulnerability", 0}, {"delivery_drift", 0},
		{"issue_occurrence", 0}, {"issue_evidence", 1}, {"issue_ack", 1},
	} {
		var count int64
		if err = db.Table(check.table).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != check.want {
			t.Fatalf("%s 保留 %d 条，期望 %d", check.table, count, check.want)
		}
	}
}
