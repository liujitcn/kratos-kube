package task

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/go-kratos/kratos/v3/log"
	projectstream "github.com/liujitcn/kratos-kube/backend/internal/stream"
	"github.com/liujitcn/kube-kit/inventory"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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
	owner       string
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
		stream, err := startWatch(ctx, v1.ListOptions{ResourceVersion: version, AllowWatchBookmarks: true})
		if err == nil {
			err = s.consumeResourceWatch(ctx, cluster, plan, selection, collection.selection.Namespace, stream, &version)
			stream.Stop()
		}
		if isResourceVersionExpired(err) {
			var synced string
			synced, err = s.resyncResourceCollection(ctx, cluster, plan, collection)
			if synced != "" {
				version = synced
			}
			if err == nil {
				continue
			}
		}
		if err != nil {
			return s.interruptCollection(ctx, cluster, selection, collection.selection.Namespace, version, err)
		}
		// 防止持续关闭的流产生高频重试。
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	return nil
}

// resyncResourceCollection 在 resourceVersion 过期后重新 List 一个资源范围，并以完整快照替换当前投影。
func (s *MonitorTask) resyncResourceCollection(ctx context.Context, cluster clusterRecord, plan resourceWatchPlan, collection resourceWatchScope) (string, error) {
	selection := collection.selection
	listContext, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var items []*unstructured.Unstructured
	var resourceVersion string
	var err error
	if collection.metadataOnly {
		var page *v1.PartialObjectMetadataList
		page, err = plan.metadata.Resource(selection.Resource.GVR).Namespace(selection.Namespace).List(listContext, v1.ListOptions{})
		if err != nil {
			return "", err
		}
		resourceVersion = page.GetResourceVersion()
		items = make([]*unstructured.Unstructured, 0, len(page.Items))
		for i := range page.Items {
			items = append(items, resourceMetadataObject(selection.Resource, &page.Items[i]))
		}
	} else {
		var page *unstructured.UnstructuredList
		page, err = plan.client.Resource(selection.Resource.GVR).Namespace(selection.Namespace).List(listContext, v1.ListOptions{})
		if err != nil {
			return "", err
		}
		resourceVersion = page.GetResourceVersion()
		items = make([]*unstructured.Unstructured, 0, len(page.Items))
		for i := range page.Items {
			items = append(items, &page.Items[i])
		}
	}
	if resourceVersion == "" {
		return "", fmt.Errorf("%s 重同步未返回 resourceVersion", selection.Resource.Kind)
	}
	observation := plan.observation
	// 不同资源类型会并行重同步，快照中的所有者映射只能读取。
	observation.owners = make(map[string]string, len(plan.observation.owners)+len(items))
	maps.Copy(observation.owners, plan.observation.owners)
	for _, obj := range items {
		if owners := obj.GetOwnerReferences(); len(owners) > 0 {
			observation.owners[string(obj.GetUID())] = string(owners[0].UID)
		} else {
			delete(observation.owners, string(obj.GetUID()))
		}
	}
	now := time.Now().Truncate(time.Millisecond)
	_, err = s.saveCollectionWithOwner(ctx, cluster, inventory.Collection{Selection: selection, Items: items, ResourceVersion: resourceVersion}, observation, now, plan.owner, true)
	if err != nil {
		return "", err
	}
	err = s.reconcileWatchProjection(ctx, cluster, selection.Resource, now)
	if err != nil {
		return resourceVersion, err
	}
	if s.eventBus != nil {
		eventID := fmt.Sprintf("resync:%d:%s:%s", cluster.ID, selection.Resource.Kind, resourceVersion)
		s.notifyResourceChange(ctx, cluster, eventID, projectstream.ResourceResyncedEvent, now)
	}
	return resourceVersion, nil
}

// consumeResourceWatch 顺序提交同一范围的事件，只有事务成功后才推进监听版本。
func (s *MonitorTask) consumeResourceWatch(ctx context.Context, cluster clusterRecord, plan resourceWatchPlan, selection inventory.Resource, namespace string, stream watch.Interface, version *string) error {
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
			case *v1.PartialObjectMetadata:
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
			now := time.Now().Truncate(time.Millisecond)
			err = s.saveResourceWatchEvent(ctx, cluster, selection, namespace, event.Type, obj, plan.observation, *version, now)
			if err != nil {
				return err
			}
			*version = obj.GetResourceVersion()
			if event.Type != watch.Bookmark {
				err = s.reconcileWatchProjection(ctx, cluster, selection, now)
				if err != nil {
					return err
				}
			}
		}
	}
}

// saveResourceWatchEvent 原子提交单资源观测及采集版本。删除仅作用于事件指定的 UID。
func (s *MonitorTask) saveResourceWatchEvent(ctx context.Context, cluster clusterRecord, selection inventory.Resource, namespace string, action watch.EventType, obj *unstructured.Unstructured, observation resourceObservation, previousVersion string, now time.Time) error {
	if action != watch.Bookmark && (obj.GetUID() == "" || obj.GetResourceVersion() == "") {
		return fmt.Errorf("监听返回无效资源身份")
	}
	var err error
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err = lockCollectionCluster(tx, cluster)
		if err != nil {
			return err
		}
		status := "ready"
		if action == watch.Deleted {
			status = "deleted"
		}
		_, err = saveLockedCheckpoint(tx, clusterScope{cluster.TenantID, cluster.ProjectID, cluster.ID}, selection.GVR.Group, selection.GVR.Version, selection.Kind, namespace, obj.GetResourceVersion(), s.instanceID, status, "", now, false)
		if err != nil {
			return err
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
	if err != nil {
		return err
	}
	if action != watch.Bookmark && s.eventBus != nil {
		eventID := fmt.Sprintf("%d:%s:%s", cluster.ID, obj.GetUID(), obj.GetResourceVersion())
		s.notifyResourceChange(ctx, cluster, eventID, projectstream.ResourceChangedEvent, now)
	}
	return nil
}

// notifyResourceChange 只发送失效通知，通知失败不能中断已提交投影的监听。
func (s *MonitorTask) notifyResourceChange(ctx context.Context, cluster clusterRecord, eventID, eventType string, now time.Time) {
	err := s.eventBus.Publish(ctx, cluster.TenantID, eventID, eventType, map[string]any{
		"observed_at": now.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		log.Warn("资源刷新通知未送达", "cluster_id", cluster.ID, "error_type", fmt.Sprintf("%T", err))
	}
}

// interruptCollection 记录监听失败，保留最后一次完整投影及已确认版本。
func (s *MonitorTask) interruptCollection(ctx context.Context, cluster clusterRecord, selection inventory.Resource, namespace, version string, watchErr error) error {
	if ctx.Err() != nil {
		return nil
	}
	status, message := 3, "资源监听中断，等待重新同步"
	if apierrors.IsForbidden(watchErr) || apierrors.IsUnauthorized(watchErr) {
		status, message = 4, "资源监听权限不足"
	}
	var err error
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err = lockCollectionCluster(tx, cluster)
		if err != nil {
			return err
		}
		result := resourceWatchCoverage(tx, cluster, selection, version).Where("status=2").Updates(map[string]any{"status": status, "error_message": message})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		checkpointStatus := "interrupted"
		if status == 4 {
			checkpointStatus = "permission_denied"
		} else if isResourceVersionExpired(watchErr) {
			checkpointStatus = "resync_required"
		}
		_, err = saveLockedCheckpoint(tx, clusterScope{cluster.TenantID, cluster.ProjectID, cluster.ID}, selection.GVR.Group, selection.GVR.Version, selection.Kind, namespace, version, s.instanceID, checkpointStatus, message, time.Now().Truncate(time.Millisecond), false)
		return err
	})
	return errors.Join(fmt.Errorf("%s: %s", selection.Kind, message), err)
}

// isResourceVersionExpired 判断错误是否要求重新 List 后再建立 watch。
func isResourceVersionExpired(err error) bool {
	return apierrors.IsResourceExpired(err) || apierrors.IsGone(err)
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
func newResourceWatchPlan(config *rest.Config, kube kubernetes.Interface, observation resourceObservation, owner string) (resourceWatchPlan, error) {
	watchConfig := rest.CopyConfig(config)
	watchConfig.Timeout = 0
	client, err := dynamic.NewForConfig(watchConfig)
	if err != nil {
		return resourceWatchPlan{}, err
	}
	var reader metadata.Interface
	reader, err = metadata.NewForConfig(watchConfig)
	return resourceWatchPlan{client: client, kubernetes: kube, metadata: reader, observation: observation, owner: owner}, err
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
