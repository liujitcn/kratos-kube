package app

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
)

// AlertRecordCase 提供alert_record的授权查询业务。
type AlertRecordCase struct {
	*biz.BaseCase
	alertRecordRepo *gendata.AlertRecordRepository
	clusterInfoRepo *gendata.ClusterInfoRepository
}

// NewAlertRecordCase 创建alert_record查询业务。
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

// ListAlert 查询授权列表。
func (s *AlertRecordCase) ListAlert(ctx context.Context, req *appv1.ListAlertRequest) (*appv1.ListAlertResponse, error) {
	rows, total, err := listObservation[appv1.AlertOverview](ctx, s.BaseCase, new(s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, "alert_record", observationFilter{ClusterId: req.ClusterId, Namespace: req.Namespace, View: req.View, Kind: req.Kind, Keyword: req.Keyword, PageNum: req.PageNum, PageSize: req.PageSize, ResourceUid: req.ResourceUid, Severity: req.Severity})
	if err != nil {
		return nil, err
	}
	return &appv1.ListAlertResponse{Alerts: rows, Total: total}, nil
}

// GetAlert 查询授权详情。
func (s *AlertRecordCase) GetAlert(ctx context.Context, req *appv1.GetAlertRequest) (*appv1.GetAlertResponse, error) {
	row, err := getObservation[appv1.AlertOverview](ctx, s.BaseCase, new(s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, "alert_record", req.View, req.Id)
	if err != nil {
		return nil, err
	}
	return &appv1.GetAlertResponse{Alert: row}, nil
}

const alertProjection = "r.id, r.cluster_id, c.name AS cluster_name, r.namespace, r.kind, r.title AS name, r.reason, CAST(r.last_observed_at AS CHAR) AS observed_at, r.resource_uid, r.message, r.severity, r.status, r.name AS resource_name, r.api_group, COALESCE(CAST(r.resource_id AS CHAR), '') AS resource_id"
