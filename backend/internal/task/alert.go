package task

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"time"

	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	"github.com/liujitcn/kratos-admin/backend/pkg/notification"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/alert"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type alertRule struct {
	ID, MessageCategoryID                                  int64
	UpdatedAt                                              time.Time
	Name                                                   string
	Namespace                                              *string
	SignalType, Severity, DurationSeconds, IntervalSeconds int
	ConditionConfig, NotificationConfig                    string
}

type alertObservation struct {
	ID                                                          int64
	UID, APIGroup, Kind, Namespace, Name, HealthReason, Summary string
	HealthStatus                                                int
}

// evaluateAlerts 仅根据本次成功观测的资源投影评估启用规则。
func (s *MonitorTask) evaluateAlerts(ctx context.Context, cluster clusterRecord, now time.Time, eventsObserved bool) error {
	// 已确认删除的资源可能由前一轮增量监听标记，按删除状态清理遗留告警。
	err := s.db.WithContext(ctx).Exec(`UPDATE alert_record a JOIN resource_info r ON r.id=a.resource_id AND r.cluster_id=a.cluster_id AND r.tenant_id=a.tenant_id SET a.status=4,a.active_key=NULL,a.closed_at=?,a.updated_at=? WHERE a.tenant_id=? AND a.cluster_id=? AND a.active_key=1 AND r.removed_at IS NOT NULL`, now, now, cluster.TenantID, cluster.ID).Error
	if err != nil {
		return err
	}
	var rules []alertRule
	err = s.db.WithContext(ctx).Table("alert_rule").Where("tenant_id=? AND project_id=? AND (cluster_id IS NULL OR cluster_id=?) AND status=1 AND deleted_at=0", cluster.TenantID, cluster.ProjectID, cluster.ID).Find(&rules).Error
	if err != nil {
		return err
	}
	for _, rule := range rules {
		condition, parseErr := alert.ParseCondition(rule.SignalType, rule.ConditionConfig)
		if parseErr != nil {
			continue
		}
		if rule.SignalType != 2 || eventsObserved {
			query := s.db.WithContext(ctx).Table("resource_info").Where("tenant_id=? AND cluster_id=? AND api_group=? AND kind=? AND observed_at=? AND removed_at IS NULL", cluster.TenantID, cluster.ID, condition.APIGroup, condition.Kind, now)
			if rule.Namespace != nil {
				query = query.Where("namespace=?", *rule.Namespace)
			}
			var observations []alertObservation
			err = query.Find(&observations).Error
			if err != nil {
				return err
			}
			for _, value := range observations {
				matched, valid := alertMatches(rule.SignalType, condition, value, now)
				if rule.SignalType == 2 {
					var count int64
					err = s.db.WithContext(ctx).Table("resource_event").Where("tenant_id=? AND cluster_id=? AND resource_uid=? AND reason=? AND last_occurred_at>=?", cluster.TenantID, cluster.ID, value.UID, condition.EventReason, now.Add(-time.Duration(condition.WindowSeconds)*time.Second)).Count(&count).Error
					if err != nil {
						return err
					}
					matched, valid = count > 0, true
					value.HealthReason = condition.EventReason
				}
				if !valid {
					continue
				}
				_, err = s.applyAlert(ctx, cluster, rule, value, matched, now)
				if err != nil {
					return err
				}
			}
		}
		if rule.NotificationConfig != "" && rule.NotificationConfig != "null" {
			err = s.publishRuleAlerts(ctx, cluster, rule, now)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// applyAlert 维护同一告警指纹的活动周期和持续时间。
func (s *MonitorTask) applyAlert(ctx context.Context, cluster clusterRecord, rule alertRule, value alertObservation, matched bool, now time.Time) (int64, error) {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s", rule.ID, cluster.ID, value.UID)))
	fingerprint := hex.EncodeToString(digest[:])
	var resultID int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var clusterID int64
		err := tx.Table("cluster_info").Select("id").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND tenant_id=? AND project_id=? AND status=1 AND deleted_at=0", cluster.ID, cluster.TenantID, cluster.ProjectID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&clusterID).Error
		if err == gorm.ErrRecordNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		var active alertRule
		err = tx.Table("alert_rule").Where("id=? AND tenant_id=? AND project_id=? AND status=1 AND deleted_at=0", rule.ID, cluster.TenantID, cluster.ProjectID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&active).Error
		if err == gorm.ErrRecordNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(active, rule) {
			return nil
		}
		var current struct {
			ID                              int64
			Status                          int
			FirstObservedAt, LastObservedAt time.Time
		}
		query := tx.Table("alert_record").Where("tenant_id=? AND cluster_id=? AND fingerprint=? AND active_key=1", cluster.TenantID, cluster.ID, fingerprint)
		result := query.Clauses(clause.Locking{Strength: "UPDATE"}).Limit(1).Scan(&current)
		if result.Error != nil {
			return result.Error
		}
		if current.ID == 0 {
			if !matched {
				return nil
			}
			status := 1
			var firedAt *time.Time
			if rule.DurationSeconds == 0 {
				status = 2
				firedAt = &now
			}
			values := map[string]any{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "rule_id": rule.ID, "rule_name": rule.Name, "fingerprint": fingerprint, "active_key": 1, "resource_id": value.ID, "resource_uid": value.UID, "api_group": value.APIGroup, "kind": value.Kind, "namespace": value.Namespace, "name": value.Name, "severity": rule.Severity, "title": rule.Name, "reason": value.HealthReason, "message": "", "status": status, "first_observed_at": now, "last_observed_at": now, "fired_at": firedAt}
			err = tx.Table("alert_record").Create(values).Error
			if err != nil {
				return err
			}
			if status == 2 {
				return query.Select("id").Scan(&resultID).Error
			}
			return nil
		}
		if now.Sub(current.LastObservedAt) < time.Duration(rule.IntervalSeconds)*time.Second {
			return nil
		}
		update := map[string]any{"last_observed_at": now, "reason": value.HealthReason}
		if !matched {
			update["status"] = 3
			update["active_key"] = nil
			update["closed_at"] = now
		} else if current.Status == 1 && now.Sub(current.FirstObservedAt) >= time.Duration(rule.DurationSeconds)*time.Second {
			update["status"] = 2
			update["fired_at"] = now
			resultID = current.ID
		} else if current.Status == 2 {
			resultID = current.ID
		}
		return tx.Table("alert_record").Where("id=?", current.ID).Updates(update).Error
	})
	return resultID, err
}

// publishRuleAlerts 将已触发和恢复的告警按阶段发布站内信，失败时后续采集重试。
func (s *MonitorTask) publishRuleAlerts(ctx context.Context, cluster clusterRecord, rule alertRule, now time.Time) error {
	var config struct {
		UserIDs []int64  `json:"user_ids"`
		Phases  []string `json:"phases"`
	}
	err := json.Unmarshal([]byte(rule.NotificationConfig), &config)
	if err != nil {
		return err
	}
	if len(config.UserIDs) == 0 {
		return nil
	}
	if len(config.Phases) == 0 {
		config.Phases = []string{"firing", "resolved"}
	}
	var userIDs []int64
	err = s.db.WithContext(ctx).Table("base_user").Where("tenant_id=? AND id IN ? AND status=1 AND deleted_at=0", cluster.TenantID, config.UserIDs).Pluck("id", &userIDs).Error
	if err != nil {
		return err
	}
	if len(userIDs) == 0 {
		return nil
	}
	audiences := make([]notification.Audience, 0, len(userIDs))
	for _, userID := range userIDs {
		audiences = append(audiences, notification.Audience{Type: basev1.MessageAudienceType_MESSAGE_AUDIENCE_TYPE_USER, ID: userID})
	}
	category := "KUBE_ALERT"
	if rule.MessageCategoryID > 0 {
		category = ""
		err = s.db.WithContext(ctx).Table("base_message_category").Where("id=? AND status=1 AND deleted_at=0", rule.MessageCategoryID).Pluck("code", &category).Error
		if err != nil {
			return err
		}
		if category == "" {
			return fmt.Errorf("告警消息分类不存在或已禁用")
		}
	}
	for _, phase := range config.Phases {
		query := s.db.WithContext(ctx).Table("alert_record a").Where("a.tenant_id=? AND a.cluster_id=? AND a.rule_id=? AND a.fired_at IS NOT NULL", cluster.TenantID, cluster.ID, rule.ID)
		switch phase {
		case "firing":
			query = query.Where("a.status IN (2,3) AND a.fired_at>=?", now.Add(-24*time.Hour))
		case "resolved":
			query = query.Where("a.status=3 AND a.closed_at>=?", now.Add(-24*time.Hour))
		default:
			continue
		}
		// 底座消息幂等键避免正常轮询及进程重启造成重复通知。
		var rows []struct {
			ID                                      int64
			Severity                                int
			RuleName, Kind, Namespace, Name, Reason string
			FiredAt, ClosedAt                       time.Time
		}
		err = query.Where("NOT EXISTS (SELECT 1 FROM base_message b WHERE b.tenant_id=a.tenant_id AND b.source='kube.alert' AND b.idempotency_key=CONCAT('alert:',a.id,':',?))", phase).Order("a.id").Limit(100).Find(&rows).Error
		if err != nil {
			return err
		}
		for _, row := range rows {
			title := "监控告警触发"
			occurred := row.FiredAt
			if phase == "resolved" {
				title = "监控告警恢复"
				occurred = row.ClosedAt
			}
			params := fmt.Sprintf(`{"id":"%d","view":"alerts","cluster_id":"%d"}`, row.ID, cluster.ID)
			content := fmt.Sprintf("规则：%s\n级别：%d\n集群：%d\n资源：%s %s/%s\n原因：%s\n时间：%s", row.RuleName, row.Severity, cluster.ID, row.Kind, row.Namespace, row.Name, row.Reason, occurred.Format(time.RFC3339))
			_, err = notification.Publish(ctx, notification.Message{TenantID: cluster.TenantID, CategoryCode: category, Title: title, Content: content, ActionType: basev1.MessageActionType_MESSAGE_ACTION_TYPE_VIEW_KEY, ActionTarget: "KUBE_ALERT", ActionParams: params, Audiences: audiences, Source: "kube.alert", IdempotencyKey: "alert:" + strconv.FormatInt(row.ID, 10) + ":" + phase})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// alertMatches 判断已支持的健康和指标条件，无法评估时保留活动告警。
func alertMatches(signal int, condition alert.Condition, value alertObservation, now time.Time) (bool, bool) {
	switch signal {
	case 1:
		if value.HealthStatus == 0 || value.HealthStatus == 7 || len(condition.HealthStatuses) == 0 {
			return false, false
		}
		return slices.Contains(condition.HealthStatuses, value.HealthStatus), true
	case 3:
		if condition.Threshold == nil || !slices.Contains([]string{"cpu_usage_percent", "memory_usage_percent"}, condition.Metric) {
			return false, false
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal([]byte(value.Summary), &fields) != nil {
			return false, false
		}
		var metric *float64
		if raw, ok := fields[condition.Metric]; !ok || json.Unmarshal(raw, &metric) != nil || metric == nil {
			return false, false
		}
		return *metric >= *condition.Threshold, true
	case 4:
		var fields struct {
			NotAfter string `json:"certificate_not_after"`
		}
		if json.Unmarshal([]byte(value.Summary), &fields) != nil || condition.Threshold == nil {
			return false, false
		}
		deadline, err := time.Parse(time.RFC3339, fields.NotAfter)
		if err != nil {
			return false, false
		}
		return deadline.Sub(now).Hours()/24 <= *condition.Threshold, true
	default:
		return false, false
	}
}
