package admin

import (
	"testing"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/testutil"
)

// TestApplicationVisibility 验证列表和详情只统计可见部署，排除草稿和删除版本。
func TestApplicationVisibility(t *testing.T) {
	db, repos, _ := testutil.MySQL(t)
	ctx := testutil.ProjectContext(t, db)
	err := db.Table("cluster_service").Create(map[string]any{"id": 71001, "tenant_id": 710, "project_id": 71001, "code": "app", "name": "app"}).Error
	if err != nil {
		t.Fatal(err)
	}
	for i, status := range []int{2, 2, 1, 2} {
		err = db.Table("cluster_service_version").Create(map[string]any{"id": 71001 + i, "cluster_service_id": 71001, "version": []string{"first", "published", "draft", "deleted"}[i], "status": status, "deleted_at": i / 3}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	for i, cluster := range []int{71001, 71002, 71003, 71001} {
		err = db.Table("cluster_service_deployment").Create(map[string]any{"cluster_service_id": 71001, "cluster_id": cluster, "namespace": []string{"prod", "private", "other", "old"}[i], "status": []int{3, 3, 3, 6}[i]}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	s := &ClusterServiceCase{BaseCase: &biz.BaseCase{}, tx: data.NewTransaction(repos), services: data.NewClusterServiceRepository(repos), versions: data.NewClusterServiceVersionRepository(repos), deployments: data.NewClusterServiceDeploymentRepository(repos), upgrades: data.NewClusterServiceUpgradeRepository(repos), clusters: data.NewClusterInfoRepository(repos)}
	_, err = s.GetClusterServiceVersion(ctx, &adminv1.GetClusterServiceVersionRequest{Id: "71003", ExpectedDigest: "stale"})
	if err == nil {
		t.Fatal("已过期的版本摘要不能读取新草稿")
	}
	var page *adminv1.PageClusterServiceResponse
	page, err = s.PageClusterService(ctx, &adminv1.PageClusterServiceRequest{PageNum: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Applications) != 1 || page.Applications[0].DeploymentCount != 1 || page.Applications[0].LatestVersion != "published" {
		t.Fatalf("列表统计错误 %v", page)
	}
	var detail *adminv1.ClusterServiceDetail
	detail, err = s.GetClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: "71001"})
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Deployments) != 2 || detail.Application.DeploymentCount != 1 || detail.Application.LatestVersion != "published" {
		t.Fatalf("详情统计错误 %v", detail)
	}
	for _, deployment := range detail.Deployments {
		if deployment.ClusterId != "71001" {
			t.Fatal("返回了未授权部署")
		}
	}
}
