package task

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/testutil"
	"github.com/liujitcn/kube-kit/inventory"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/rest"
)

// TestWatchPlanOwner 验证重建监听计划不会丢弃租约标识。
func TestWatchPlanOwner(t *testing.T) {
	plan, err := newResourceWatchPlan(&rest.Config{Host: "https://localhost"}, nil, resourceObservation{}, "collector-a")
	if err != nil || plan.owner != "collector-a" {
		t.Fatalf("监听租约未保留 %q %v", plan.owner, err)
	}
}

// TestLatestIssueFacts 验证同一异常重复重算时不受事实读取顺序影响。
func TestLatestIssueFacts(t *testing.T) {
	now := time.Now()
	old := issueFact{SourceID: 2, ObservedAt: now.Add(-time.Hour), LifecycleStatus: "recovered"}
	active := issueFact{SourceID: 3, ObservedAt: now, LifecycleStatus: "active"}
	for _, facts := range [][]issueFact{{old, active}, {active, old}} {
		got := latestIssueFacts(facts, clusterScope{})
		if len(got) != 1 || got[0].LifecycleStatus != "active" {
			t.Fatalf("错误的异常项状态 %v", got)
		}
	}
}

// TestCollectorLeaseAndProjection 覆盖租约互斥、接管、重复重同步与异常和拓扑投影。
func TestCollectorLeaseAndProjection(t *testing.T) {
	db, _, clients := testutil.MySQL(t)
	ctx := testutil.ProjectContext(t, db)
	monitor := NewMonitorTask(clients)
	cluster := clusterScope{710, 71001, 71001}
	now := time.Now().UTC().Truncate(time.Millisecond)
	var err error
	for _, step := range []struct {
		owner    string
		offset   time.Duration
		expected bool
	}{{"a", 0, true}, {"b", time.Second, false}, {"b", 2 * time.Minute, true}} {
		var ok bool
		ok, err = monitor.AcquireCollectorLease(ctx, cluster, step.owner, now.Add(step.offset), time.Minute)
		if err != nil || ok != step.expected {
			t.Fatalf("获取租约异常 %v %v %v", step, ok, err)
		}
	}
	err = monitor.SaveCheckpoint(ctx, cluster, "", "v1", "Pod", "", "1", "a", "ready", "", now, false)
	if err == nil {
		t.Fatal("旧持有者仍能覆盖检查点")
	}
	for i := range 2 {
		err = monitor.SaveCheckpoint(ctx, cluster, "", "v1", "Pod", "", strconv.Itoa(i+1), "b", "ready", "", now, true)
		if err != nil {
			t.Fatal(err)
		}
	}
	var checkpoints []models.CollectorCheckpoint
	err = db.Where("cluster_id=? AND kind=?", cluster.ClusterID, "Pod").Find(&checkpoints).Error
	if err != nil || len(checkpoints) != 1 || checkpoints[0].ResyncCount != 2 || checkpoints[0].ResourceVersion != "2" {
		t.Fatalf("检查点不幂等 %v %v", checkpoints, err)
	}
	for _, item := range []struct{ kind, uid, summary, labels string }{{"Service", "svc", `{"service_selector":{"app":""}}`, "{}"}, {"Pod", "one", `{"owner_uid":"rs"}`, `{"app":""}`}, {"Pod", "two", "{}", "{}"}} {
		err = db.Table("resource_info").Create(map[string]any{"tenant_id": 710, "cluster_id": 71001, "api_version": "v1", "api_resource": item.kind, "kind": item.kind, "name": item.uid, "uid": item.uid, "category": 3, "health_status": 4, "summary": item.summary, "labels": item.labels, "observed_at": now}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	err = db.Table("alert_record").Create(map[string]any{"tenant_id": 710, "cluster_id": 71001, "rule_id": 1, "rule_name": "test", "fingerprint": "test", "active_key": 1, "severity": 3, "title": "test", "message": "test", "status": 2, "first_observed_at": now, "last_observed_at": now}).Error
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		err = monitor.ReconcileCluster(ctx, cluster, true, now.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		err = monitor.ReconcileResourceEdges(ctx, cluster, now.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
	}
	for table, expect := range map[string]int64{"issue_info": 4, "resource_edge": 2} {
		var count int64
		err = db.Table(table).Where("cluster_id=?", cluster.ClusterID).Count(&count).Error
		if err != nil || count != expect {
			t.Errorf("%s 期望 %d 条，得到 %d 条 %v", table, expect, count, err)
		}
	}
	err = db.Table("resource_info").Where("cluster_id=? AND uid='svc'", cluster.ClusterID).Update("removed_at", now).Error
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		err = monitor.ReconcileResourceEdges(ctx, cluster, now.Add(time.Duration(i+2)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
	}
	var closed models.ResourceEdge
	err = db.Where("cluster_id=? AND from_uid='svc'", cluster.ClusterID).Take(&closed).Error
	if err != nil || !closed.ValidFrom.Equal(now) || closed.ValidTo == nil || !closed.ValidTo.Equal(now.Add(2*time.Second)) {
		t.Fatalf("拓扑边有效期异常 %v %v", closed, err)
	}

}

// TestConcurrentWatchLocks 验证并发重算时同集群共用同一把锁。
func TestConcurrentWatchLocks(t *testing.T) {
	var monitor MonitorTask
	var group sync.WaitGroup
	var total int
	for range 20 {
		group.Go(func() {
			lock := monitor.watchProjectionLock(42)
			lock.Lock()
			defer lock.Unlock()
			total++
		})
	}
	group.Wait()
	if total != 20 {
		t.Fatalf("重算次数 %d", total)
	}
}

// TestWatchTransaction 验证版本冲突回滚、轮询让位和租约失效后的中断处理。
func TestWatchTransaction(t *testing.T) {
	db, _, clients := testutil.MySQL(t)
	ctx := testutil.ProjectContext(t, db)
	monitor := NewMonitorTask(clients)
	cluster := clusterRecord{TenantID: 710, ProjectID: 71001, ID: 71001, AuthType: 2}
	scope := clusterScope{710, 71001, 71001}
	now := time.Now().Truncate(time.Millisecond)
	ok, err := monitor.AcquireCollectorLease(ctx, scope, monitor.instanceID, now, time.Minute)
	if !ok || err != nil {
		t.Fatal("获取租约失败", err)
	}
	selection := inventory.Selection{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "pods"}, Kind: "Pod", Namespaced: true}}
	collection := inventory.Collection{Selection: selection, ResourceVersion: "1"}
	_, err = monitor.saveCollectionWithOwner(ctx, cluster, collection, resourceObservation{}, now, monitor.instanceID, false)
	if err != nil {
		t.Fatal(err)
	}
	collection.ResourceVersion = "poll"
	_, err = monitor.saveCollectionWithOwner(ctx, cluster, collection, resourceObservation{}, now, "", false)
	if err != nil {
		t.Fatal(err)
	}
	check := func(version string) {
		t.Helper()
		for _, table := range []string{"resource_collection", "collector_checkpoint"} {
			var row struct{ ResourceVersion, Status string }
			err = db.Table(table).Where("cluster_id=? AND kind='Pod'", cluster.ID).Take(&row).Error
			if err != nil || row.ResourceVersion != version || (table == "resource_collection" && row.Status != "2") || (table == "collector_checkpoint" && row.Status != "ready") {
				t.Fatalf("%s 预期版本 %s，得到 %v %v", table, version, row, err)
			}
		}
	}
	check("1")
	obj := &unstructured.Unstructured{}
	obj.SetResourceVersion("2")
	err = monitor.saveResourceWatchEvent(ctx, cluster, selection.Resource, "", watch.Bookmark, obj, resourceObservation{}, "stale", now)
	if err == nil {
		t.Fatal("错误版本没有回滚")
	}
	check("1")
	err = monitor.saveResourceWatchEvent(ctx, cluster, selection.Resource, "", watch.Bookmark, obj, resourceObservation{}, "1", now)
	if err != nil {
		t.Fatal(err)
	}
	check("2")
	ok, err = monitor.AcquireCollectorLease(ctx, scope, "next", now.Add(2*time.Minute), time.Minute)
	if !ok || err != nil {
		t.Fatal("接管失败", err)
	}
	err = monitor.interruptCollection(ctx, cluster, selection.Resource, "", "2", errors.New("断开"))
	if err == nil {
		t.Fatal("租约过期后不应记录中断")
	}
	check("2")
}

// TestResourceEdges 验证同名扩展资源不参与服务匹配，重复路由只保留一条边。
func TestResourceEdges(t *testing.T) {
	rows := []*models.ResourceInfo{
		{UID: "svc", Kind: "Service", Namespace: "one", Name: "api", Summary: `{"service_selector":{"app":""}}`},
		{UID: "pod", Kind: "Pod", Namespace: "one", Labels: `{"app":""}`},
		{UID: "other", Kind: "Pod", Namespace: "two", Labels: `{"app":""}`},
		{UID: "missing", Kind: "Pod", Namespace: "one", Labels: `{"other":""}`},
		{UID: "custom", Kind: "Pod", APIGroup: "example.org", Namespace: "one", Labels: `{"app":""}`},
		{UID: "ing", Kind: "Ingress", APIGroup: "networking.k8s.io", Namespace: "one", Summary: `{"ingress_backends":[{"service_name":"api"},{"service_name":"api"}]}`},
	}
	edges := resourceEdges(rows)
	if len(edges) != 2 {
		t.Fatalf("关系异常 %v", edges)
	}
	if _, ok := edges[edgeKey{"svc", "pod", "selector", "service_selector"}]; !ok {
		t.Fatal("未匹配空值标签")
	}
}

// TestCollectionFailure 验证任务结果保留超时语义并隐藏原始连接错误。
func TestCollectionFailure(t *testing.T) {
	cause := errors.New("private endpoint")
	for _, failure := range []error{cause, errors.Join(cause, context.DeadlineExceeded)} {
		err := collectionFailure(failure)
		if strings.Contains(err.Error(), cause.Error()) || errors.Is(err, context.DeadlineExceeded) != errors.Is(failure, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	}
}
