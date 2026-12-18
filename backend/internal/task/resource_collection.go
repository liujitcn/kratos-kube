package task

import (
	"context"
	"encoding/json"
	"maps"
	"time"

	"github.com/liujitcn/kube-kit/inventory"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// saveCollection 在同一事务内保存范围覆盖、资源摘要及观测版本。
func (s *MonitorTask) saveCollection(ctx context.Context, cluster clusterRecord, collection inventory.Collection, observation resourceObservation, now time.Time) (int, error) {
	return s.saveCollectionWithOwner(ctx, cluster, collection, observation, now, "")
}

// saveCollectionWithOwner 在采集器租约约束下保存范围覆盖、资源摘要及观测版本。
func (s *MonitorTask) saveCollectionWithOwner(ctx context.Context, cluster clusterRecord, collection inventory.Collection, observation resourceObservation, now time.Time, owner string) (int, error) {
	selection := collection.Selection.Resource
	gvr := selection.GVR
	scope := 1
	if selection.Namespaced {
		scope = 2
	}
	coverage := map[string]any{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "api_group": gvr.Group, "api_version": gvr.Version, "api_resource": gvr.Resource, "kind": selection.Kind, "scope_type": scope, "namespace": "", "status": 2, "error_message": ""}
	if collection.Err != nil {
		coverage["status"] = 5
		coverage["error_message"] = collection.Reason()
		if collection.Reason() == "Forbidden" || collection.Reason() == "Unauthorized" {
			coverage["status"] = 4
		}
		var err error
		err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			err = s.assertCollectorLease(tx, clusterScope{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ID}, owner, now)
			if err != nil {
				return err
			}
			return tx.Table("resource_collection").Clauses(clause.OnConflict{DoUpdates: clause.Assignments(coverage)}).Create(coverage).Error
		})
		return 7, err
	}
	coverage["resource_version"] = collection.ResourceVersion
	coverage["last_synced_at"] = now
	worst := 1
	var err error
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err = s.assertCollectorLease(tx, clusterScope{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ID}, owner, now)
		if err != nil {
			return err
		}
		err = tx.Table("resource_collection").Clauses(clause.OnConflict{DoUpdates: clause.Assignments(coverage)}).Create(coverage).Error
		if err != nil {
			return err
		}
		for _, obj := range collection.Items {
			var state int
			state, err = saveResourceProjection(tx, cluster, selection, obj, observation, resourceAncestors(string(obj.GetUID()), observation.owners), now, 4)
			if err != nil {
				return err
			}
			if state == 3 || state == 4 {
				worst = max(worst, state)
			}
		}
		// 仅在本次完整采集范围内记录已消失的资源。
		condition := "tenant_id=? AND cluster_id=? AND api_group=? AND kind=? AND removed_at IS NULL AND observed_at < ?"
		args := []any{cluster.TenantID, cluster.ID, gvr.Group, selection.Kind, now}
		err = tx.Exec(`INSERT INTO resource_change (tenant_id,cluster_id,resource_id,resource_uid,api_group,api_version,kind,namespace,name,change_type,resource_version,previous_resource_version,changed_fields,health_status,reason,observed_at)
			SELECT tenant_id,cluster_id,id,uid,api_group,api_version,kind,namespace,name,3,resource_version,resource_version,JSON_ARRAY(),6,'Removed',? FROM resource_info WHERE `+condition+` ON DUPLICATE KEY UPDATE id=resource_change.id`, append([]any{now}, args...)...).Error
		if err != nil {
			return err
		}
		return tx.Table("resource_info").Where(condition, args...).Update("removed_at", now).Error
	})
	return worst, err
}

// saveResourceProjection 保存单个资源的投影和对应的变化，不协调其他资源。
func saveResourceProjection(tx *gorm.DB, cluster clusterRecord, selection inventory.Resource, obj *unstructured.Unstructured, observation resourceObservation, ancestors []string, now time.Time, debutType int) (int, error) {
	gvr := selection.GVR
	state, reason, fields := resourceSummary(obj, observation)
	fields["ancestor_uids"] = ancestors
	fields["related_uids"] = observation.related[string(obj.GetUID())]
	raw, err := json.Marshal(fields)
	if err != nil {
		return 7, err
	}
	var previous struct {
		ID              int64
		ResourceVersion string
		Summary         string
		Labels          string
		HealthStatus    int
		HealthReason    string
	}
	result := tx.Table("resource_info").Select("id, resource_version, summary, labels, health_status, health_reason").Where("cluster_id=? AND tenant_id=? AND uid=?", cluster.ID, cluster.TenantID, string(obj.GetUID())).Limit(1).Scan(&previous)
	if result.Error != nil {
		return 7, result.Error
	}
	labels := resourceLabels(obj.GetLabels())
	var encodedLabels []byte
	encodedLabels, err = json.Marshal(labels)
	if err != nil {
		return 7, err
	}
	var createdAt *time.Time
	if timestamp := obj.GetCreationTimestamp(); !timestamp.IsZero() {
		createdAt = &timestamp.Time
	}
	appName := labels["app.kubernetes.io/name"]
	if appName == "" {
		appName = labels["app"]
	}
	values := map[string]any{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "api_group": gvr.Group, "api_version": gvr.Version, "api_resource": gvr.Resource, "kind": selection.Kind, "namespace": obj.GetNamespace(), "name": obj.GetName(), "uid": string(obj.GetUID()), "resource_version": obj.GetResourceVersion(), "category": resourceCategory(gvr.Group, selection.Kind), "health_status": state, "health_reason": reason, "app_name": appName, "labels": string(encodedLabels), "object_created_at": createdAt, "summary": string(raw), "observed_at": now, "removed_at": nil}
	err = tx.Table("resource_info").Clauses(clause.OnConflict{DoUpdates: clause.Assignments(values)}).Create(values).Error
	if err != nil {
		return 7, err
	}
	if previous.ResourceVersion != obj.GetResourceVersion() || previous.ID == 0 {
		var id int64
		err = tx.Table("resource_info").Select("id").Where("cluster_id=? AND tenant_id=? AND uid=?", cluster.ID, cluster.TenantID, string(obj.GetUID())).Scan(&id).Error
		if err != nil {
			return 7, err
		}
		changeType := 2
		if previous.ID == 0 {
			changeType = debutType
		}
		differences := []fieldDifference{}
		if previous.ID != 0 {
			differences, err = summaryChanges(selection.Kind, previous.Summary, string(raw))
			if err != nil {
				return 7, err
			}
			if previous.HealthStatus != state {
				differences = append(differences, fieldDifference{Path: "status.health_status", Before: previous.HealthStatus, After: state, BeforePresent: true, AfterPresent: true})
			}
			if previous.HealthReason != reason {
				differences = append(differences, fieldDifference{Path: "status.health_reason", Before: previous.HealthReason, After: reason, BeforePresent: true, AfterPresent: true})
			}
			var oldLabels map[string]string
			if previous.Labels != "" {
				err = json.Unmarshal([]byte(previous.Labels), &oldLabels)
				if err != nil {
					return 7, err
				}
			}
			if !maps.Equal(oldLabels, labels) {
				differences = append(differences, fieldDifference{Path: "metadata.labels", Before: oldLabels, After: labels, BeforePresent: oldLabels != nil, AfterPresent: true})
			}
		}
		changedFields := make([]string, 0, len(differences))
		for _, diff := range differences {
			changedFields = append(changedFields, diff.Path)
		}
		var changedJSON, diffsJSON []byte
		changedJSON, err = json.Marshal(changedFields)
		if err != nil {
			return 7, err
		}
		diffsJSON, err = json.Marshal(differences)
		if err != nil {
			return 7, err
		}
		change := map[string]any{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "resource_id": id, "resource_uid": string(obj.GetUID()), "api_group": gvr.Group, "api_version": gvr.Version, "kind": selection.Kind, "namespace": obj.GetNamespace(), "name": obj.GetName(), "change_type": changeType, "change_category": changeCategory(differences), "resource_version": obj.GetResourceVersion(), "previous_resource_version": previous.ResourceVersion, "changed_fields": string(changedJSON), "field_diffs": string(diffsJSON), "health_status": state, "reason": reason, "observed_at": now}
		err = tx.Table("resource_change").Clauses(clause.OnConflict{DoUpdates: clause.Assignments(map[string]any{"id": gorm.Expr("id")})}).Create(change).Error
		if err != nil {
			return 7, err
		}
	}
	return state, nil
}

var monitorSelections = []inventory.Selection{
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}, Kind: "Namespace"}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "nodes"}, Kind: "Node"}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "pods"}, Kind: "Pod", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, Kind: "Deployment", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "statefulsets"}, Kind: "StatefulSet", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "daemonsets"}, Kind: "DaemonSet", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "replicasets"}, Kind: "ReplicaSet", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "jobs"}, Kind: "Job", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"}, Kind: "CronJob", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "services"}, Kind: "Service", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"}, Kind: "Ingress", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}, Kind: "PersistentVolumeClaim", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumes"}, Kind: "PersistentVolume"}},
}

var monitorDeliverySelections = []inventory.Selection{
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}, Kind: "CustomResourceDefinition"}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"}, Kind: "HorizontalPodAutoscaler", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "storage.k8s.io", Version: "v1", Resource: "storageclasses"}, Kind: "StorageClass"}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "discovery.k8s.io", Version: "v1", Resource: "endpointslices"}, Kind: "EndpointSlice", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gateways"}, Kind: "Gateway", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "cert-manager.io", Version: "v1", Resource: "certificates"}, Kind: "Certificate", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "applications"}, Kind: "Application", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Resource: "kustomizations"}, Kind: "Kustomization", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "helm.toolkit.fluxcd.io", Version: "v2", Resource: "helmreleases"}, Kind: "HelmRelease", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "aquasecurity.github.io", Version: "v1", Resource: "vulnerabilityreports"}, Kind: "VulnerabilityReport", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "aquasecurity.github.io", Version: "v1", Resource: "clustervulnerabilityreports"}, Kind: "ClusterVulnerabilityReport"}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "aquasecurity.github.io", Version: "v1alpha1", Resource: "vulnerabilityreports"}, Kind: "VulnerabilityReport", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "aquasecurity.github.io", Version: "v1alpha1", Resource: "clustervulnerabilityreports"}, Kind: "ClusterVulnerabilityReport"}},
}
