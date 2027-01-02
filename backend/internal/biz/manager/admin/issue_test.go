package admin

import (
	"strconv"
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/testutil"
)

// TestIssueProjection 验证资源异常回退、跨项目检查点隔离和持久化证据时间窗口。
func TestIssueProjection(t *testing.T) {
	db, repos, _ := testutil.MySQL(t)
	ctx := testutil.ProjectContext(t, db)
	s := newTestIssueCase(repos)
	now := time.Now()
	var err error
	for _, row := range []struct {
		uid, namespace string
		cluster        int64
		removed        *time.Time
	}{
		{"visible", "", 71001, nil}, {"removed", "", 71001, &now}, {"other", "", 71002, nil}, {"namespace", "dev", 71001, nil},
	} {
		err = db.Table("resource_info").Create(map[string]any{"tenant_id": 710, "cluster_id": row.cluster, "api_version": "v1", "api_resource": "nodes", "kind": "Node", "namespace": row.namespace, "name": row.uid, "uid": row.uid, "category": 3, "health_status": 4, "observed_at": now, "removed_at": row.removed}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	req := &adminv1.PageIssueRequest{PageNum: 1, PageSize: 10, Namespace: new(""), Severity: 3}
	for _, project := range []int64{71002, 71001} {
		row := models.CollectorCheckpoint{TenantID: 710, ProjectID: project, ClusterID: 71001, Kind: "Node", APIVersion: "v1", ResourceVersion: "1", Status: "ready", LeaseUntil: now}
		err = db.Create(&row).Error
		if err != nil {
			t.Fatal(err)
		}
		if project == 71001 {
			break
		}
		var page *adminv1.PageIssueResponse
		page, err = s.PageIssue(ctx, req)
		if err != nil || page.Total != 1 || len(page.Issues) != 1 || page.Issues[0].Name != "visible" {
			t.Fatalf("回退查询异常 %v %v", page, err)
		}
	}
	issue := models.IssueInfo{ID: 71001, TenantID: 710, ProjectID: 71001, ClusterID: 71001, Name: "persistent", LifecycleStatus: "active", Severity: 3, Fingerprint: "scope", FirstObservedAt: now, LastObservedAt: now}
	err = db.Create(&issue).Error
	if err != nil {
		t.Fatal(err)
	}
	var page *adminv1.PageIssueResponse
	page, err = s.PageIssue(ctx, req)
	if err != nil || page.Total != 1 || len(page.Issues) != 1 || page.Issues[0].Name != "persistent" {
		t.Fatalf("持久化查询异常 %v %v", page, err)
	}
	for _, when := range []time.Time{now, now.Add(-2 * time.Hour)} {
		err = db.Create(&models.IssueEvidence{IssueID: issue.ID, ObservedAt: when, Summary: "sample"}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	var detail *adminv1.IssueContext
	detail, err = s.GetIssueContext(ctx, &adminv1.GetIssueContextRequest{Id: page.Issues[0].Id, TimeWindowSeconds: 3600})
	if err != nil || len(detail.Evidence) != 2 {
		t.Fatalf("证据范围异常 %v %v", detail, err)
	}
	for _, status := range []adminv1.IssueHandlingStatus{adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_ACKNOWLEDGED, adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_ACKNOWLEDGED, adminv1.IssueHandlingStatus_ISSUE_HANDLING_STATUS_OPEN} {
		var updated *adminv1.Issue
		updated, err = s.UpdateIssueHandling(ctx, &adminv1.UpdateIssueHandlingRequest{Id: page.Issues[0].Id, Status: status})
		if err != nil || updated.HandlingStatus != status {
			t.Fatalf("更新处理状态失败 %v %v", updated, err)
		}
	}
	var acks []models.IssueAck
	err = db.Where("issue_id=?", issue.ID).Find(&acks).Error
	if err != nil || len(acks) != 1 || acks[0].EndedAt == nil {
		t.Fatalf("确认记录重复或未关闭 %v %v", acks, err)
	}

}

// TestDerivedIssuePaging 验证未完成全量投影时也能按严重程度跨来源查询千条之后的异常。
func TestDerivedIssuePaging(t *testing.T) {
	db, repos, _ := testutil.MySQL(t)
	ctx := testutil.ProjectContext(t, db)
	s := newTestIssueCase(repos)
	now := time.Now()
	rows := make([]models.ResourceInfo, 1001)
	for i := range rows {
		name := "node-" + strconv.Itoa(i)
		rows[i] = models.ResourceInfo{TenantID: 710, ClusterID: 71001, APIVersion: "v1", APIResource: "nodes", Kind: "Node", Name: name, UID: name, Labels: "{}", Summary: "{}", Category: 3, HealthStatus: 3, ObservedAt: now.Add(time.Duration(i) * time.Millisecond)}
	}
	rows[0].HealthStatus = 4
	err := db.CreateInBatches(rows, 100).Error
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("alert_record").Create(map[string]any{"tenant_id": 710, "cluster_id": 71001, "rule_id": 1, "rule_name": "rule", "fingerprint": "rule", "active_key": 1, "severity": 3, "title": "alarm", "message": "sample", "status": 2, "first_observed_at": now, "last_observed_at": now.Add(-time.Second)}).Error
	if err != nil {
		t.Fatal(err)
	}
	var result *adminv1.PageIssueResponse
	result, err = s.PageIssue(ctx, &adminv1.PageIssueRequest{PageNum: 1, PageSize: 2})
	if err != nil || result.Total != 1002 || len(result.Issues) != 2 || result.Issues[0].Name != "node-0" || result.Issues[1].Category != adminv1.IssueCategory_ISSUE_CATEGORY_ALERT {
		t.Fatalf("排序或总数量错误 %v %v", result, err)
	}
	var first *adminv1.Issue
	first, err = s.GetIssue(ctx, &adminv1.GetIssueRequest{Id: result.Issues[0].Id})
	if err != nil || first.Name != "node-0" {
		t.Fatalf("派生详情不一致 %v %v", first, err)
	}
	result, err = s.PageIssue(ctx, &adminv1.PageIssueRequest{PageNum: 11, PageSize: 100})
	if err != nil || len(result.Issues) != 2 || result.Issues[1].Name != "node-1" {
		t.Fatalf("尾页数据错误 %v %v", result, err)
	}
}

// newTestIssueCase 为派生和持久化路径装配同一组真实事务仓储。
func newTestIssueCase(repos *data.Data) *IssueCase {
	return NewIssueCase(&biz.BaseCase{}, data.NewClusterInfoRepository(repos), data.NewAlertRecordRepository(repos),
		data.NewResourceInfoRepository(repos), data.NewResourceEventRepository(repos), data.NewResourceChangeRepository(repos),
		data.NewAssessmentItemRepository(repos), data.NewIssueInfoRepository(repos), data.NewIssueEvidenceRepository(repos),
		data.NewIssueAckRepository(repos), data.NewCollectorCheckpointRepository(repos), data.NewTransaction(repos))
}
