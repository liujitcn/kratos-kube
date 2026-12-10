package task

import (
	"context"
	"time"

	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/events"
	"gorm.io/gorm/clause"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// collectEvents 保存原生事件的身份、原因及发生时间，避免将任意事件正文写入共享查询投影。
func (s *MonitorTask) collectEvents(ctx context.Context, cluster clusterRecord, kube *client.Client, now time.Time) error {
	items, err := events.List(ctx, kube.Kubernetes, "", "", false, 1000)
	if err != nil {
		return err
	}
	for _, event := range items {
		kind := 1
		if event.Type == "Warning" {
			kind = 2
		} else if event.Type != "Normal" {
			kind = 3
		}
		last := events.Time(event)
		if last.IsZero() {
			last = now
		}
		first := event.FirstTimestamp.Time
		if first.IsZero() {
			first = last
		}
		group, _ := schema.ParseGroupVersion(event.InvolvedObject.APIVersion)
		values := map[string]any{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "event_uid": string(event.UID), "event_namespace": event.Namespace, "resource_uid": string(event.InvolvedObject.UID), "api_group": group.Group, "kind": event.InvolvedObject.Kind, "namespace": event.InvolvedObject.Namespace, "name": event.InvolvedObject.Name, "event_type": kind, "reason": event.Reason, "message": "", "event_count": max(int32(1), event.Count), "first_occurred_at": first, "last_occurred_at": last, "observed_at": now}
		err = s.db.WithContext(ctx).Table("resource_event").Clauses(clause.OnConflict{DoUpdates: clause.Assignments(values)}).Create(values).Error
		if err != nil {
			return err
		}
	}
	return nil
}
