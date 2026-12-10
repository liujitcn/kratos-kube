package admin

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/alert"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gen/field"
	"gorm.io/gorm/clause"
	"k8s.io/apimachinery/pkg/util/validation"
)

// AlertRuleCase 提供alert_rule业务查询。
type AlertRuleCase struct {
	*biz.BaseCase
	alertRecordRepo *gendata.AlertRecordRepository
	alertRuleRepo   *gendata.AlertRuleRepository
	clusterInfoRepo *gendata.ClusterInfoRepository
	tx              gendata.Transaction
	platform        *data.PlatformReferences
}

// NewAlertRuleCase 创建业务查询。
func NewAlertRuleCase(
	baseCase *biz.BaseCase,
	alertRecordRepo *gendata.AlertRecordRepository,
	alertRuleRepo *gendata.AlertRuleRepository,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	tx gendata.Transaction,
	platform *data.PlatformReferences,
) *AlertRuleCase {
	return &AlertRuleCase{
		BaseCase:        baseCase,
		alertRecordRepo: alertRecordRepo,
		alertRuleRepo:   alertRuleRepo,
		clusterInfoRepo: clusterInfoRepo,
		tx:              tx,
		platform:        platform,
	}
}

// PageAlertRule 分页查询授权记录。
func (s *AlertRuleCase) PageAlertRule(ctx context.Context, req *adminv1.PageAlertRuleRequest) (*adminv1.PageAlertRuleResponse, error) {
	rows, total, err := pageRows[adminv1.AlertRule](ctx, s.BaseCase, new(s.alertRuleRepo.Query(ctx).AlertRule.WithContext(ctx).DO).Unscoped(), nil, alertruleRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Namespace: req.Namespace, Keyword: req.Keyword, Status: req.Status, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageAlertRuleResponse{AlertRules: rows, Total: total}, nil
}

// GetAlertRule 查询指定授权记录。
func (s *AlertRuleCase) GetAlertRule(ctx context.Context, req *adminv1.GetAlertRuleRequest) (*adminv1.AlertRule, error) {
	return getRow[adminv1.AlertRule](ctx, s.BaseCase, new(s.alertRuleRepo.Query(ctx).AlertRule.WithContext(ctx).DO).Unscoped(), nil, alertruleRead, req.GetId())
}

// SaveAlertRule 保存指定项目的告警规则并终止配置已变更的活动周期。
func (s *AlertRuleCase) SaveAlertRule(ctx context.Context, req *adminv1.SaveAlertRuleRequest) (*adminv1.AlertRule, error) {
	identity, tenantID, projectID, err := authorizeProject(ctx, s.BaseCase, s.platform, req.TenantId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	if req.Code == "" || utf8.RuneCountInString(req.Code) > 64 || req.Name == "" || utf8.RuneCountInString(req.Name) > 100 || utf8.RuneCountInString(req.Remark) > 500 || req.Status < 1 || req.Status > 2 || req.Severity < 1 || req.Severity > 3 || req.DurationSeconds < 0 || req.IntervalSeconds <= 0 {
		return nil, errorsx.InvalidArgument("无效的告警规则配置")
	}
	var condition alert.Condition
	condition, err = alert.ParseCondition(int(req.SignalType), req.ConditionConfig)
	if err != nil {
		return nil, errorsx.InvalidArgument(err.Error())
	}
	if req.Namespace != nil && *req.Namespace != "" && len(validation.IsDNS1123Label(*req.Namespace)) > 0 {
		return nil, errorsx.InvalidArgument("命名空间无效")
	}
	var notification any
	notification, err = optionalJSON(req.NotificationConfig)
	if err != nil {
		return nil, err
	}
	if notification != nil {
		var config struct {
			UserIDs []int64  `json:"user_ids"`
			Phases  []string `json:"phases"`
		}
		err = json.Unmarshal([]byte(req.NotificationConfig), &config)
		if err != nil {
			return nil, errorsx.InvalidArgument("通知接收人配置无效")
		}
		if slices.ContainsFunc(config.Phases, func(phase string) bool { return phase != "firing" && phase != "resolved" }) {
			return nil, errorsx.InvalidArgument("通知阶段无效")
		}
		for _, userID := range config.UserIDs {
			if userID <= 0 {
				return nil, errorsx.InvalidArgument("通知接收人无效")
			}
		}
		if len(config.UserIDs) > 0 {
			var count int64
			var uniqueIDs = slices.Compact(slices.Sorted(slices.Values(config.UserIDs)))
			count, err = s.platform.CountUsers(ctx, tenantID, uniqueIDs)
			if err != nil {
				return nil, err
			}
			if count != int64(len(uniqueIDs)) {
				return nil, errorsx.InvalidArgument("通知接收人不存在、已禁用或不属于该租户")
			}
		}
	}
	var clusterID, categoryID any
	if req.ClusterId != "" {
		var cluster *adminv1.ClusterInfo
		cluster, err = getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), nil, clusterinfoRead, req.ClusterId)
		if err != nil {
			return nil, err
		}
		if cluster.TenantId != req.TenantId || cluster.ProjectId != req.ProjectId {
			return nil, errorsx.InvalidArgument("集群不属于所属项目")
		}
		clusterID = req.ClusterId
	}
	if req.MessageCategoryId != "" {
		var count int64
		count, err = s.platform.CountMessageCategory(ctx, req.MessageCategoryId)
		if err != nil {
			return nil, err
		}
		if count != 1 {
			return nil, errorsx.InvalidArgument("消息分类不存在或未启用")
		}
		categoryID = req.MessageCategoryId
	}
	id := req.Id
	owner := map[string]any{"tenant_id": tenantID, "project_id": projectID}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		// 所有规则变更与评估任务使用相同的规则行锁顺序。
		if id != "" {
			var previous struct {
				ClusterID                                                      *int64
				Namespace                                                      *string
				Status, SignalType, DurationSeconds, IntervalSeconds, Severity int32
				ConditionConfig                                                string
			}
			err = data.TakeProjection(new(s.alertRuleRepo.Query(ctx).AlertRule.WithContext(ctx).DO).Unscoped().Where(ownerConditions(owner)...).Where(field.NewUnsafeFieldRaw("id=? AND deleted_at=0", id)).Clauses(clause.Locking{Strength: "UPDATE"}), &previous)
			if err != nil {
				return err
			}
			previousCondition, _ := alert.ParseCondition(int(previous.SignalType), previous.ConditionConfig)
			previousCluster := ""
			if previous.ClusterID != nil {
				previousCluster = strconv.FormatInt(*previous.ClusterID, 10)
			}
			if req.Status == 2 || previous.Status != int32(req.Status) || previous.SignalType != int32(req.SignalType) || !reflect.DeepEqual(previousCondition, condition) || previous.DurationSeconds != req.DurationSeconds || previous.IntervalSeconds != req.IntervalSeconds || previous.Severity != int32(req.Severity) || previousCluster != req.ClusterId || !reflect.DeepEqual(previous.Namespace, req.Namespace) {
				err = s.terminateRuleAlerts(ctx, id, tenantID)
				if err != nil {
					return err
				}
			}
		}
		id, err = saveConfig(new(s.alertRuleRepo.Query(ctx).AlertRule.WithContext(ctx).DO).Unscoped(), id, owner, map[string]any{"cluster_id": clusterID, "namespace": req.Namespace, "code": req.Code, "name": req.Name, "signal_type": req.SignalType, "severity": req.Severity, "condition_config": req.ConditionConfig, "duration_seconds": req.DurationSeconds, "interval_seconds": req.IntervalSeconds, "message_category_id": categoryID, "notification_config": notification, "remark": req.Remark, "status": req.Status}, identity.UserId)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAlertRule(ctx, &adminv1.GetAlertRuleRequest{Id: id})
}

// DeleteAlertRule 软删除规则并终止尚未结束的周期。
func (s *AlertRuleCase) DeleteAlertRule(ctx context.Context, req *adminv1.DeleteAlertRuleRequest) (*emptypb.Empty, error) {
	row, err := s.GetAlertRule(ctx, &adminv1.GetAlertRuleRequest{Id: req.Id})
	if err != nil {
		return nil, err
	}
	var identity *authdata.UserTokenPayload
	var tenantID, projectID int64
	identity, tenantID, projectID, err = authorizeProject(ctx, s.BaseCase, s.platform, row.TenantId, row.ProjectId)
	if err != nil {
		return nil, err
	}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		err = deleteConfig(new(s.alertRuleRepo.Query(ctx).AlertRule.WithContext(ctx).DO).Unscoped(), req.Id, map[string]any{"tenant_id": tenantID, "project_id": projectID}, identity.UserId)
		if err != nil {
			return err
		}
		return s.terminateRuleAlerts(ctx, req.Id, tenantID)
	})
	return &emptypb.Empty{}, err
}

// terminateRuleAlerts 结束当前规则的活动告警并保留历史记录。
func (s *AlertRuleCase) terminateRuleAlerts(ctx context.Context, id string, tenantID int64) error {
	_, err := new(s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).DO).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND rule_id=? AND active_key=1", tenantID, id)).Updates(map[string]any{"status": 4, "active_key": nil, "closed_at": time.Now(), "updated_at": time.Now()})
	return err
}

var alertruleRead = readSpec{
	table:      models.TableNameAlertRule,
	project:    true,
	softDelete: true,
	filters:    []string{"tenant_id", "project_id", "cluster_id", "namespace", "status"},
	search:     []string{"name", "code"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.project_id AS CHAR),'') AS project_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  r.namespace,
  r.code,
  r.name,
  r.signal_type,
  r.severity,
  COALESCE(CAST(r.condition_config AS CHAR),'') AS condition_config,
  r.duration_seconds,
  r.interval_seconds,
  COALESCE(CAST(r.message_category_id AS CHAR),'') AS message_category_id,
  COALESCE(CAST(r.notification_config AS CHAR),'') AS notification_config,
  r.remark,
  r.status,
  COALESCE(CAST(r.created_by AS CHAR),'') AS created_by,
  COALESCE(CAST(r.updated_by AS CHAR),'') AS updated_by,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at,
  COALESCE(CAST(r.deleted_at AS CHAR),'') AS deleted_at`,
}
