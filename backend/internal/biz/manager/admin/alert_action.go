package admin

import (
	"context"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"gorm.io/gen/field"
	"gorm.io/gorm/clause"
)

// AlertActionCase 提供alert_action业务查询。
type AlertActionCase struct {
	*biz.BaseCase
	alertActionRepo *gendata.AlertActionRepository
	alertRecordRepo *gendata.AlertRecordRepository
	clusterInfoRepo *gendata.ClusterInfoRepository
	tx              gendata.Transaction
}

// NewAlertActionCase 创建业务查询。
func NewAlertActionCase(
	baseCase *biz.BaseCase,
	alertActionRepo *gendata.AlertActionRepository,
	alertRecordRepo *gendata.AlertRecordRepository,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	tx gendata.Transaction,
) *AlertActionCase {
	return &AlertActionCase{
		BaseCase:        baseCase,
		alertActionRepo: alertActionRepo,
		alertRecordRepo: alertRecordRepo,
		clusterInfoRepo: clusterInfoRepo,
		tx:              tx,
	}
}

// PageAlertAction 分页查询授权记录。
func (s *AlertActionCase) PageAlertAction(ctx context.Context, req *adminv1.PageAlertActionRequest) (*adminv1.PageAlertActionResponse, error) {
	rows, total, err := pageRows[adminv1.AlertAction](ctx, s.BaseCase, new(s.alertActionRepo.Query(ctx).AlertAction.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, alertactionRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, AlertId: req.AlertId, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageAlertActionResponse{AlertActions: rows, Total: total}, nil
}

// GetAlertAction 查询指定授权记录。
func (s *AlertActionCase) GetAlertAction(ctx context.Context, req *adminv1.GetAlertActionRequest) (*adminv1.AlertAction, error) {
	return getRow[adminv1.AlertAction](ctx, s.BaseCase, new(s.alertActionRepo.Query(ctx).AlertAction.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, alertactionRead, req.GetId())
}

// CreateAlertAction 事务记录告警的人工处理，并保持告警生命周期独立。
func (s *AlertActionCase) CreateAlertAction(ctx context.Context, req *adminv1.CreateAlertActionRequest) (*adminv1.AlertAction, error) {
	identity, err := s.GetAuthInfo(ctx)
	if err != nil || identity == nil || identity.UserId <= 0 {
		return nil, errorsx.Unauthenticated("用户认证失败")
	}
	if req.ActionType < 1 || req.ActionType > 3 || utf8.RuneCountInString(req.Remark) > 1000 || (req.ActionType == 3 && req.Remark == "") {
		return nil, errorsx.InvalidArgument("告警处理参数无效")
	}
	var record *adminv1.AlertRecord
	record, err = getRow[adminv1.AlertRecord](ctx, s.BaseCase, new(s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, alertrecordRead, req.AlertId)
	if err != nil {
		return nil, err
	}
	var id int64
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		var current struct {
			ID, TenantID, ClusterID int64
			Status                  int32
			AcknowledgedBy          *int64
		}
		err = data.TakeProjection(new(s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).DO).Unscoped().Where(field.NewUnsafeFieldRaw("id=? AND tenant_id=? AND cluster_id=?", record.Id, record.TenantId, record.ClusterId)).Clauses(clause.Locking{Strength: "UPDATE"}), &current)
		if err != nil {
			return err
		}
		now := time.Now()
		if req.ActionType != 3 {
			if current.Status != 2 {
				return errorsx.InvalidArgument("只有告警中的记录可确认或取消确认")
			}
			if (req.ActionType == 1 && current.AcknowledgedBy != nil) || (req.ActionType == 2 && current.AcknowledgedBy == nil) {
				return errorsx.InvalidArgument("告警确认状态已改变，请刷新")
			}
			values := map[string]any{"acknowledged_by": nil, "acknowledged_at": nil, "updated_at": now}
			if req.ActionType == 1 {
				values["acknowledged_by"] = identity.UserId
				values["acknowledged_at"] = now
			}
			recordQuery := s.alertRecordRepo.Query(ctx).AlertRecord
			_, err = recordQuery.WithContext(ctx).Where(recordQuery.ID.Eq(current.ID)).Updates(values)
			if err != nil {
				return err
			}
		}
		action := models.AlertAction{TenantID: current.TenantID, ClusterID: current.ClusterID, AlertID: current.ID, ActionType: int32(req.ActionType), UserID: identity.UserId, Remark: req.Remark, OccurredAt: now, CreatedAt: now}
		err = s.alertActionRepo.Create(ctx, &action)
		if err != nil {
			return err
		}
		id = action.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetAlertAction(ctx, &adminv1.GetAlertActionRequest{Id: strconv.FormatInt(id, 10)})
}

var alertactionRead = readSpec{
	table:          models.TableNameAlertAction,
	project:        false,
	softDelete:     false,
	includeRetired: true,
	filters:        []string{"tenant_id", "cluster_id", "alert_id"},
	search:         []string{},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  COALESCE(CAST(r.alert_id AS CHAR),'') AS alert_id,
  r.action_type,
  COALESCE(CAST(r.user_id AS CHAR),'') AS user_id,
  r.remark,
  COALESCE(CAST(r.occurred_at AS CHAR),'') AS occurred_at,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at`,
}
