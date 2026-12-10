package task

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kube-kit/inventory"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"
)

// resourceWatchPlan 保存成功提交的全量观测版本和本轮跨资源摘要上下文。
type resourceWatchPlan struct {
	client      dynamic.Interface
	kubernetes  kubernetes.Interface
	metadata    metadata.Interface
	collections []resourceWatchScope
	observation resourceObservation
}

type resourceWatchScope struct {
	selection    inventory.Selection
	version      string
	metadataOnly bool
}

// watchResourceCollection 从已提交的 List 版本监听资源变更，断开后从最后确认版本继续。
func (s *MonitorTask) watchResourceCollection(ctx context.Context, cluster clusterRecord, plan resourceWatchPlan, collection resourceWatchScope) error {
	selection := collection.selection.Resource
	version := collection.version
	startWatch := plan.client.Resource(selection.GVR).Namespace(collection.selection.Namespace).Watch
	if collection.metadataOnly {
		startWatch = plan.metadata.Resource(selection.GVR).Namespace(collection.selection.Namespace).Watch
	}
	for ctx.Err() == nil {
		stream, err := startWatch(ctx, metav1.ListOptions{ResourceVersion: version, AllowWatchBookmarks: true})
		if err != nil {
			return s.interruptCollection(ctx, cluster, selection, version, err)
		}
		err = s.consumeResourceWatch(ctx, cluster, plan, selection, stream, &version)
		stream.Stop()
		if err != nil {
			return s.interruptCollection(ctx, cluster, selection, version, err)
		}
		// 防止持续关闭的流产生高频重试。
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	return nil
}

// consumeResourceWatch 顺序提交同一范围的事件，只有事务成功后才推进监听版本。
func (s *MonitorTask) consumeResourceWatch(ctx context.Context, cluster clusterRecord, plan resourceWatchPlan, selection inventory.Resource, stream watch.Interface, version *string) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-stream.ResultChan():
			if !ok {
				return nil
			}
			if event.Type == watch.Error {
				return apierrors.FromObject(event.Object)
			}
			var obj *unstructured.Unstructured
			switch value := event.Object.(type) {
			case *unstructured.Unstructured:
				obj = value
			case *metav1.PartialObjectMetadata:
				obj = resourceMetadataObject(selection, value)
			}
			if obj == nil || obj.GetResourceVersion() == "" {
				return fmt.Errorf("监听返回无效资源版本")
			}
			var err error
			if selection.GVR.Group == "" && selection.Kind == "Secret" && (event.Type == watch.Added || event.Type == watch.Modified) {
				certificateCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				err = enrichTLSMetadata(certificateCtx, plan.kubernetes, []*unstructured.Unstructured{obj})
				cancel()
				if err != nil {
					// 保留最新资源身份，证书读取失败时显示未知，避免使用旧版本证书信息。
					obj.Object["certificate_summary"] = map[string]any{"certificate_observation_status": "unavailable"}
				}
			}
			err = s.saveResourceWatchEvent(ctx, cluster, selection, event.Type, obj, plan.observation, *version, time.Now().Truncate(time.Millisecond))
			if err != nil {
				return err
			}
			*version = obj.GetResourceVersion()
		}
	}
}

// saveResourceWatchEvent 原子提交单资源观测及采集版本。删除仅作用于事件指定的 UID。
func (s *MonitorTask) saveResourceWatchEvent(ctx context.Context, cluster clusterRecord, selection inventory.Resource, action watch.EventType, obj *unstructured.Unstructured, observation resourceObservation, previousVersion string, now time.Time) error {
	if action != watch.Bookmark && (obj.GetUID() == "" || obj.GetResourceVersion() == "") {
		return fmt.Errorf("监听返回无效资源身份")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current clusterRecord
		err := tx.Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND tenant_id=? AND project_id=? AND status=1 AND deleted_at=0", cluster.ID, cluster.TenantID, cluster.ProjectID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&current).Error
		if err != nil {
			return err
		}
		if current.CredentialID != cluster.CredentialID || current.AuthType != cluster.AuthType || current.ContextName != cluster.ContextName || current.APIServer != cluster.APIServer {
			return fmt.Errorf("集群连接配置已更新")
		}
		coverage := resourceWatchCoverage(tx, cluster, selection, previousVersion)
		var scope struct{ ID int64 }
		err = coverage.Where("status=2").Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&scope).Error
		if err != nil {
			return err
		}
		err = tx.Table("resource_collection").Where("id=?", scope.ID).Updates(map[string]any{"resource_version": obj.GetResourceVersion(), "last_event_at": now, "status": 2, "error_message": ""}).Error
		if err != nil {
			return err
		}
		switch action {
		case watch.Bookmark:
			return nil
		case watch.Added, watch.Modified:
			debut := 4
			if action == watch.Added {
				debut = 1
			}
			var ancestors []string
			ancestors, err = observedResourceAncestors(tx, cluster, obj)
			if err != nil {
				return err
			}
			_, err = saveResourceProjection(tx, cluster, selection, obj, observation, ancestors, now, debut)
			return err
		case watch.Deleted:
			condition := "tenant_id=? AND cluster_id=? AND api_group=? AND kind=? AND uid=? AND removed_at IS NULL"
			args := []any{cluster.TenantID, cluster.ID, selection.GVR.Group, selection.Kind, string(obj.GetUID())}
			err = tx.Exec(`INSERT INTO resource_change (tenant_id,cluster_id,resource_id,resource_uid,api_group,api_version,kind,namespace,name,change_type,resource_version,previous_resource_version,changed_fields,health_status,reason,observed_at)
				SELECT tenant_id,cluster_id,id,uid,api_group,api_version,kind,namespace,name,3,?,resource_version,JSON_ARRAY(),6,'Removed',? FROM resource_info WHERE `+condition+` ON DUPLICATE KEY UPDATE id=resource_change.id`, append([]any{obj.GetResourceVersion(), now}, args...)...).Error
			if err != nil {
				return err
			}
			err = tx.Table("resource_info").Where(condition, args...).Updates(map[string]any{"removed_at": now, "resource_version": obj.GetResourceVersion(), "observed_at": now}).Error
			if err != nil {
				return err
			}
			return tx.Table("alert_record").Where("tenant_id=? AND cluster_id=? AND resource_uid=? AND active_key=1", cluster.TenantID, cluster.ID, string(obj.GetUID())).Updates(map[string]any{"status": 4, "active_key": nil, "closed_at": now, "updated_at": now}).Error
		default:
			return fmt.Errorf("未知资源监听事件")
		}
	})
}

// interruptCollection 记录监听失败，保留最后一次完整投影及已确认版本。
func (s *MonitorTask) interruptCollection(ctx context.Context, cluster clusterRecord, selection inventory.Resource, version string, watchErr error) error {
	if ctx.Err() != nil {
		return nil
	}
	status, message := 3, "资源监听中断，等待重新同步"
	if apierrors.IsForbidden(watchErr) || apierrors.IsUnauthorized(watchErr) {
		status, message = 4, "资源监听权限不足"
	}
	err := resourceWatchCoverage(s.db.WithContext(ctx), cluster, selection, version).Where("status=2").Updates(map[string]any{"status": status, "error_message": message}).Error
	return errors.Join(fmt.Errorf("%s: %s", selection.Kind, message), err)
}

// resourceWatchCoverage 定位当前范围及已经确认的版本，防止旧流覆盖新观测结果。
func resourceWatchCoverage(db *gorm.DB, cluster clusterRecord, selection inventory.Resource, version string) *gorm.DB {
	scope := 1
	if selection.Namespaced {
		scope = 2
	}
	return db.Table("resource_collection").Where("tenant_id=? AND cluster_id=? AND api_group=? AND api_version=? AND kind=? AND scope_type=? AND namespace='' AND BINARY resource_version=?", cluster.TenantID, cluster.ID, selection.GVR.Group, selection.GVR.Version, selection.Kind, scope, version)
}

// newResourceWatchPlan 创建使用任务生命周期控制超时的动态客户端。
func newResourceWatchPlan(config *rest.Config, kube kubernetes.Interface, observation resourceObservation) (resourceWatchPlan, error) {
	watchConfig := rest.CopyConfig(config)
	watchConfig.Timeout = 0
	client, err := dynamic.NewForConfig(watchConfig)
	if err != nil {
		return resourceWatchPlan{}, err
	}
	var reader metadata.Interface
	reader, err = metadata.NewForConfig(watchConfig)
	return resourceWatchPlan{client: client, kubernetes: kube, metadata: reader, observation: observation}, err
}

// observedResourceAncestors 根据增量对象和当前已提交的控制器投影解析祖先关系。
func observedResourceAncestors(tx *gorm.DB, cluster clusterRecord, obj *unstructured.Unstructured) ([]string, error) {
	ancestors := []string{}
	owners := obj.GetOwnerReferences()
	if len(owners) == 0 {
		return ancestors, nil
	}
	seen := map[string]bool{string(obj.GetUID()): true}
	for parent := string(owners[0].UID); parent != "" && !seen[parent]; {
		seen[parent] = true
		ancestors = append(ancestors, parent)
		var next string
		err := tx.Table("resource_info").Where("tenant_id=? AND cluster_id=? AND uid=? AND removed_at IS NULL", cluster.TenantID, cluster.ID, parent).Select("COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(summary,'$.owner_uid')),'null'),'')").Scan(&next).Error
		if err != nil {
			return nil, err
		}
		parent = next
	}
	return ancestors, nil
}
