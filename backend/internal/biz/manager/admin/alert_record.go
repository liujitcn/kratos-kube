package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
)

// AlertRecordCase 提供alert_record业务查询。
type AlertRecordCase struct {
	*biz.BaseCase
	alertRecordRepo *gendata.AlertRecordRepository
	clusterInfoRepo *gendata.ClusterInfoRepository
}

// NewAlertRecordCase 创建业务查询。
func NewAlertRecordCase(
	baseCase *biz.BaseCase,
	alertRecordRepo *gendata.AlertRecordRepository,
	clusterInfoRepo *gendata.ClusterInfoRepository,
) *AlertRecordCase {
	return &AlertRecordCase{
		BaseCase:        baseCase,
		alertRecordRepo: alertRecordRepo,
		clusterInfoRepo: clusterInfoRepo,
	}
}

// PageAlertRecord 分页查询授权记录。
func (s *AlertRecordCase) PageAlertRecord(ctx context.Context, req *adminv1.PageAlertRecordRequest) (*adminv1.PageAlertRecordResponse, error) {
	rows, total, err := pageRows[adminv1.AlertRecord](ctx, s.BaseCase, new(s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, alertrecordRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, Status: req.Status, PageNum: req.PageNum, PageSize: req.PageSize, ResourceUid: req.ResourceUid, Severity: req.Severity, ApiGroup: req.ApiGroup})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageAlertRecordResponse{AlertRecords: rows, Total: total}, nil
}

// GetAlertRecord 查询指定授权记录。
func (s *AlertRecordCase) GetAlertRecord(ctx context.Context, req *adminv1.GetAlertRecordRequest) (*adminv1.AlertRecord, error) {
	return getRow[adminv1.AlertRecord](ctx, s.BaseCase, new(s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, alertrecordRead, req.GetId())
}

var alertrecordRead = readSpec{
	table:          models.TableNameAlertRecord,
	project:        false,
	softDelete:     false,
	includeRetired: true,
	filters:        []string{"tenant_id", "cluster_id", "kind", "namespace", "status", "resource_uid", "severity", "api_group"},
	search:         []string{"name", "title", "reason", "kind", "api_group"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  COALESCE(CAST(r.rule_id AS CHAR),'') AS rule_id,
  r.rule_name,
  r.fingerprint,
  COALESCE(r.active_key,0) AS active_key,
  COALESCE(CAST(r.resource_id AS CHAR),'') AS resource_id,
  r.resource_uid,
  r.api_group,
  r.kind,
  r.namespace,
  r.name,
  r.severity,
  r.title,
  r.reason,
  r.message,
  COALESCE(CAST(r.evidence AS CHAR),'') AS evidence,
  r.status,
  COALESCE(CAST(r.acknowledged_by AS CHAR),'') AS acknowledged_by,
  COALESCE(CAST(r.acknowledged_at AS CHAR),'') AS acknowledged_at,
  COALESCE(CAST(r.first_observed_at AS CHAR),'') AS first_observed_at,
  COALESCE(CAST(r.last_observed_at AS CHAR),'') AS last_observed_at,
  COALESCE(CAST(r.fired_at AS CHAR),'') AS fired_at,
  COALESCE(CAST(r.closed_at AS CHAR),'') AS closed_at,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at`,
}
