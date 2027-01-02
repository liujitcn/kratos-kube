package admin

import (
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/testutil"
)

// TestTopologyCoverage 验证拓扑默认预算、权限、采集版本和截断状态。
func TestTopologyCoverage(t *testing.T) {
	db, repos, _ := testutil.MySQL(t)
	ctx := testutil.ProjectContext(t, db)
	s := NewTopologyCase(&biz.BaseCase{}, data.NewClusterInfoRepository(repos), data.NewResourceInfoRepository(repos),
		data.NewResourceEdgeRepository(repos), data.NewCollectorCheckpointRepository(repos), data.NewResourceCollectionRepository(repos))
	_, err := s.GetTopology(ctx, &adminv1.GetTopologyRequest{ClusterId: "71002"})
	if err == nil {
		t.Fatal("允许访问未授权的集群拓扑")
	}
	now := time.Now()
	for _, uid := range []string{"parent", "one", "two"} {
		err = db.Create(&models.ResourceInfo{TenantID: 710, ClusterID: 71001, APIVersion: "v1", APIResource: "pods", Kind: "Pod", Name: uid, UID: uid, Labels: "{}", Summary: "{}", Category: 3, HealthStatus: 3, ObservedAt: now}).Error
		if err != nil {
			t.Fatal(err)
		}
		if uid == "parent" {
			continue
		}
		err = db.Create(&models.ResourceEdge{TenantID: 710, ProjectID: 71001, ClusterID: 71001, FromUID: "parent", ToUID: uid, RelationType: "owns", Source: "owner", ObservedAt: now, ValidFrom: now}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	checkpoint := models.CollectorCheckpoint{TenantID: 710, ProjectID: 71001, ClusterID: 71001, Kind: "Pod", APIVersion: "v1", Status: "ready", LeaseUntil: now}
	err = db.Create(&checkpoint).Error
	if err != nil {
		t.Fatal(err)
	}
	req := &adminv1.GetTopologyRequest{ClusterId: "71001"}
	var result *adminv1.GetTopologyResponse
	result, err = s.GetTopology(ctx, req)
	if err != nil || len(result.Edges) != 2 || len(result.Nodes) != 3 || result.Coverage.Truncated || result.Coverage.Complete || result.Coverage.LimitedBy != "resync_required" {
		t.Fatalf("默认预算或空版本覆盖状态错误 %v %v", result, err)
	}
	err = db.Model(&checkpoint).Update("resource_version", "123").Error
	if err != nil {
		t.Fatal(err)
	}
	result, err = s.GetTopology(ctx, req)
	if err != nil || !result.Coverage.Complete {
		t.Fatalf("完整拓扑被标为缺失 %v %v", result, err)
	}
	req.MaxItems = 1
	result, err = s.GetTopology(ctx, req)
	if err != nil || len(result.Edges) != 1 || !result.Coverage.Truncated || result.Coverage.Complete || result.Coverage.LimitedBy != "max_items" {
		t.Fatalf("未正确标记拓扑截断 %v %v", result, err)
	}
}
