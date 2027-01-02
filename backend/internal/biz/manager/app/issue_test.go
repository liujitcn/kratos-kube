package app

import (
	"strconv"
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/testutil"
)

// TestIssueVisibility 验证列表、详情与集群概览按租户项目隔离，并拒绝归属不一致的数据。
func TestIssueVisibility(t *testing.T) {
	db, repos, _ := testutil.MySQL(t)
	ctx := testutil.ProjectContext(t, db)
	clusters := data.NewClusterInfoRepository(repos)
	s := NewIssueCase(&biz.BaseCase{}, clusters, data.NewIssueInfoRepository(repos))
	now := time.Now()
	var err error
	for i, cluster := range []int64{71001, 71002, 71003, 71001} {
		id := int64(i + 71001)
		row := models.IssueInfo{ID: id, TenantID: []int64{710, 710, 720, 710}[i], ProjectID: id, ClusterID: cluster, Name: "test", Fingerprint: strconv.FormatInt(id, 10), FirstObservedAt: now, LastObservedAt: now, LifecycleStatus: "active"}
		if err = db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	var page *appv1.ListIssueResponse
	page, err = s.ListIssue(ctx, &appv1.ListIssueRequest{PageNum: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Issues) != 1 || page.Issues[0].ClusterName != "scope-a" || page.Issues[0].Id != "71001" {
		t.Fatalf("列表越界 %v", page)
	}
	for _, id := range []string{"71001", "71002", "71003", "71004"} {
		_, err = s.GetIssue(ctx, &appv1.GetIssueRequest{Id: id})
		if (id == "71001") != (err == nil) {
			t.Fatalf("详情授权异常 %s %v", id, err)
		}
	}
	var overview *appv1.ListClusterResponse
	overview, err = NewClusterInfoCase(&biz.BaseCase{}, clusters, data.NewClusterStatusRepository(repos)).ListCluster(ctx, &appv1.ListClusterRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Clusters) != 1 || overview.Clusters[0].Id != "71001" {
		t.Fatalf("集群列表越界 %v", overview)
	}
	_, err = s.ListIssue(t.Context(), &appv1.ListIssueRequest{})
	if err == nil {
		t.Fatal("匿名请求应当失败")
	}
}
