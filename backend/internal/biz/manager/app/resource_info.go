package app

import (
	"context"
	"strconv"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/common/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"gorm.io/gen"
	"gorm.io/gen/field"
)

// ResourceInfoCase 提供resource_info的授权查询业务。
type ResourceInfoCase struct {
	*biz.BaseCase
	clusterInfoRepo  *gendata.ClusterInfoRepository
	resourceInfoRepo *gendata.ResourceInfoRepository
	monitorTask      *task.MonitorTask
}

// NewResourceInfoCase 创建resource_info查询业务。
func NewResourceInfoCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	resourceInfoRepo *gendata.ResourceInfoRepository,
	monitorTask *task.MonitorTask,
) *ResourceInfoCase {
	return &ResourceInfoCase{
		BaseCase:         baseCase,
		clusterInfoRepo:  clusterInfoRepo,
		resourceInfoRepo: resourceInfoRepo,
		monitorTask:      monitorTask,
	}
}

// ListResource 查询授权列表。
func (s *ResourceInfoCase) ListResource(ctx context.Context, req *appv1.ListResourceRequest) (*appv1.ListResourceResponse, error) {
	rows, total, err := listObservation[appv1.ResourceOverview](ctx, s.BaseCase, new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, "resource_info", observationFilter{ClusterId: req.ClusterId, Namespace: req.Namespace, View: req.View, Kind: req.Kind, Keyword: req.Keyword, PageNum: req.PageNum, PageSize: req.PageSize, ResourceUid: req.ResourceUid, RelatedUid: req.RelatedUid})
	if err != nil {
		return nil, err
	}
	return &appv1.ListResourceResponse{Resources: rows, Total: total}, nil
}

// GetResource 查询授权详情。
func (s *ResourceInfoCase) GetResource(ctx context.Context, req *appv1.GetResourceRequest) (*appv1.GetResourceResponse, error) {
	row, err := getObservation[appv1.ResourceOverview](ctx, s.BaseCase, new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, "resource_info", req.View, req.Id)
	if err != nil {
		return nil, err
	}
	return &appv1.GetResourceResponse{Resource: row}, nil
}

// ReadPodLog 查询授权 Pod 的有限日志快照。
func (s *ResourceInfoCase) ReadPodLog(ctx context.Context, req *appv1.ReadPodLogRequest) (*appv1.ReadPodLogResponse, error) {
	result, err := s.GetResource(ctx, &appv1.GetResourceRequest{Id: req.GetId(), View: "resources"})
	if err != nil {
		return nil, err
	}
	row := result.GetResource()
	if row.GetKind() != "Pod" || row.GetApiGroup() != "" {
		return nil, errorsx.InvalidArgument("仅支持 Pod 日志查询")
	}
	var clusterID int64
	clusterID, err = strconv.ParseInt(row.GetClusterId(), 10, 64)
	if err != nil {
		return nil, err
	}
	var containers []string
	var container, text string
	var truncated bool
	containers, container, text, truncated, err = s.monitorTask.ReadPodLog(ctx, clusterID, row.GetNamespace(), row.GetName(), row.GetResourceUid(), req.GetContainer(), req.GetPrevious())
	if err != nil {
		return nil, err
	}
	return &appv1.ReadPodLogResponse{Containers: containers, Container: container, Text: text, Truncated: truncated}, nil
}

const resourceProjection = `r.id, r.cluster_id, c.name AS cluster_name, r.namespace, r.kind, r.name, r.api_group,
    r.health_status, r.health_reason AS reason, CAST(r.observed_at AS CHAR) AS observed_at,
    r.uid AS resource_uid, r.health_message AS message, r.app_name,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.desired_replicas')), 'null'), '') AS desired_replicas,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.ready_replicas')), 'null'), '') AS ready_replicas,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.restart_count')), 'null'), '') AS restart_count,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.cpu_capacity_millicores')), 'null'), '') AS cpu_capacity_millicores,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.memory_capacity_bytes')), 'null'), '') AS memory_capacity_bytes,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.phase')), 'null'), '') AS phase,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.node_name')), 'null'), '') AS node_name,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.cpu_usage_percent')), 'null'), '') AS cpu_usage_percent,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.memory_usage_percent')), 'null'), '') AS memory_usage_percent,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.owner_name')), 'null'), '') AS owner_name,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.owner_kind')), 'null'), '') AS owner_kind,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.owner_uid')), 'null'), '') AS owner_uid,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.revision')), 'null'), '') AS revision,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.chart_name')), 'null'), '') AS chart_name,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.chart_version')), 'null'), '') AS chart_version,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.app_version')), 'null'), '') AS app_version,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.version_history')), 'null'), '') AS version_history,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.drifted_resources')), 'null'), '') AS drifted_resources,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.ready')), 'null'), '') AS node_ready,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.schedulable')), 'null'), '') AS node_schedulable,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.pod_count')), 'null'), '') AS node_pod_count,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.pod_capacity')), 'null'), '') AS node_pod_capacity,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.abnormal_conditions')), 'null'), '') AS node_abnormal_conditions,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.available_replicas')), 'null'), '') AS available_replicas,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.updated_replicas')), 'null'), '') AS updated_replicas,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.job_completions')), 'null'), '') AS job_completions,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.job_active')), 'null'), '') AS job_active,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.job_succeeded')), 'null'), '') AS job_succeeded,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.job_failed')), 'null'), '') AS job_failed,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.cron_schedule')), 'null'), '') AS cron_schedule,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.cron_suspended')), 'null'), '') AS cron_suspended,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.cron_active')), 'null'), '') AS cron_active,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.cron_last_schedule')), 'null'), '') AS cron_last_schedule,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.cron_last_success')), 'null'), '') AS cron_last_success,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.hpa_min_replicas')), 'null'), '') AS hpa_min_replicas,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.hpa_max_replicas')), 'null'), '') AS hpa_max_replicas,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.hpa_current_replicas')), 'null'), '') AS hpa_current_replicas,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.hpa_desired_replicas')), 'null'), '') AS hpa_desired_replicas,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.hpa_target_kind')), 'null'), '') AS hpa_target_kind,
    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.hpa_target_name')), 'null'), '') AS hpa_target_name`
const resourceActive = "r.removed_at IS NULL"

// observationFilter 描述内部观测查询筛选条件。
type observationFilter struct {
	ClusterId, Namespace, View, Kind, Keyword, ResourceUid, RelatedUid string
	PageNum, PageSize                                                  int64
	Severity                                                           *commonv1.Severity
}

// listObservation 查询授权范围内的资源及观测记录。
func listObservation[T any](ctx context.Context, baseCase *biz.BaseCase, dao gen.Dao, clusterInfoRepo *gendata.ClusterInfoRepository, table string, req observationFilter) ([]*T, int64, error) {
	query, projection, err := resourceQuery(ctx, baseCase, dao, clusterInfoRepo, table, req.View)
	if err != nil {
		return nil, 0, err
	}
	if req.Severity != nil {
		if table != "alert_record" {
			return nil, 0, errorsx.InvalidArgument("告警级别筛选仅适用于告警查询")
		}
		query = query.Where(field.NewUnsafeFieldRaw("r.severity = ?", *req.Severity))
	}
	if req.ClusterId != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.cluster_id = ?", req.ClusterId))
	}
	if req.Namespace != "" && req.RelatedUid == "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.namespace = ?", req.Namespace))
	}
	if req.Kind != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.kind = ?", req.Kind))
	}
	if req.Keyword != "" {
		if table == "alert_record" {
			query = query.Where(field.NewUnsafeFieldRaw("(r.title LIKE ? OR r.name LIKE ?)", "%"+req.Keyword+"%", "%"+req.Keyword+"%"))
		} else {
			query = query.Where(field.NewUnsafeFieldRaw("r.name LIKE ?", "%"+req.Keyword+"%"))
		}
	}
	if req.ResourceUid != "" {
		column := "r.resource_uid"
		if table == "resource_info" {
			column = "r.uid"
		}
		query = query.Where(field.NewUnsafeFieldRaw(column+" = ?", req.ResourceUid))
	}
	if req.RelatedUid != "" {
		if table != "resource_info" || req.ClusterId == "" {
			return nil, 0, errorsx.InvalidArgument("关联资源查询必须指定集群和资源视图")
		}
		query = query.Where(field.NewUnsafeFieldRaw(`r.uid <> ? AND (JSON_CONTAINS(r.summary, JSON_QUOTE(?), '$.ancestor_uids') OR JSON_CONTAINS(r.summary, JSON_QUOTE(?), '$.related_uids') OR EXISTS (
			SELECT 1 FROM resource_info parent WHERE parent.uid=? AND parent.cluster_id=r.cluster_id AND parent.tenant_id=r.tenant_id AND parent.removed_at IS NULL AND parent.api_group='helm.storage'
			AND JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.helm_release'))=parent.name AND JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.helm_namespace'))=parent.namespace))`, req.RelatedUid, req.RelatedUid, req.RelatedUid, req.RelatedUid))
	}
	var total int64
	total, err = query.Count()
	if err != nil {
		return nil, 0, err
	}
	pageSize := int(req.PageSize)
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	page := min(max(int(req.PageNum), 1), 100000)
	items := make([]*T, 0)
	order := "r.id DESC"
	switch table {
	case "resource_event":
		order = "r.last_occurred_at DESC, r.id DESC"
	case "resource_change":
		order = "r.observed_at DESC, r.id DESC"
	case "alert_record":
		order = "r.last_observed_at DESC, r.id DESC"
	}
	err = query.Select(field.NewUnsafeFieldRaw(projection)).Order(field.NewUnsafeFieldRaw(order)).Offset((page - 1) * pageSize).Limit(pageSize).Scan(&items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// getObservation 查询单条观测记录，使用与列表相同的数据权限。
func getObservation[T any](ctx context.Context, baseCase *biz.BaseCase, dao gen.Dao, clusterInfoRepo *gendata.ClusterInfoRepository, table, view, id string) (*T, error) {
	query, projection, err := resourceQuery(ctx, baseCase, dao, clusterInfoRepo, table, view)
	if err != nil {
		return nil, err
	}
	var items []*T
	err = query.Where(field.NewUnsafeFieldRaw("r.id = ?", id)).Select(field.NewUnsafeFieldRaw(projection)).Limit(1).Scan(&items)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, errorsx.ResourceNotFound("资源不存在或无访问权限")
	}
	return items[0], nil
}

// resourceQuery 根据固定视图选择表和投影，所有记录均关联授权集群。
func resourceQuery(ctx context.Context, baseCase *biz.BaseCase, dao gen.Dao, clusterInfoRepo *gendata.ClusterInfoRepository, table, view string) (gen.Dao, string, error) {
	definition, err := observationView(table, view)
	if err != nil {
		return nil, "", err
	}
	var ids []int64
	ids, err = authorizedClusters(ctx, baseCase, clusterInfoRepo, table != "resource_info" && view != "active_alerts")
	if err != nil {
		return nil, "", err
	}
	query := dao.As("r").Join(clusterInfoRepo.Query(ctx).ClusterInfo.As("c"), field.NewUnsafeFieldRaw("c.id=r.cluster_id AND c.tenant_id=r.tenant_id")).Where(field.NewUnsafeFieldRaw("r.cluster_id IN ?", ids))
	if definition.filter != "" {
		query = query.Where(field.NewUnsafeFieldRaw(definition.filter))
	}
	return query, definition.projection, nil
}

// observationView 限定业务服务查询本表允许的视图。
func observationView(table, view string) (monitorView, error) {
	if view == "" && table == "resource_info" {
		view = "resources"
	}
	definition, exists := monitorViews[view]
	if !exists || definition.table != table {
		return monitorView{}, errorsx.InvalidArgument("未知或不属于当前业务的查询视图")
	}
	return definition, nil
}

type monitorView struct {
	table, filter, projection string
}

var monitorViews = map[string]monitorView{
	"resources":      {"resource_info", resourceActive, resourceProjection},
	"workloads":      {"resource_info", resourceActive + " AND r.category=3", resourceProjection},
	"issues":         {"resource_info", resourceActive + " AND r.health_status IN (3,4,6)", resourceProjection},
	"nodes":          {"resource_info", resourceActive + " AND r.api_group='' AND r.kind='Node'", resourceProjection},
	"namespaces":     {"resource_info", resourceActive + " AND r.api_group='' AND r.kind='Namespace'", resourceProjection},
	"release":        {"resource_info", resourceActive + " AND ((r.api_group,r.kind) IN (('argoproj.io','Application'),('kustomize.toolkit.fluxcd.io','Kustomization'),('helm.toolkit.fluxcd.io','HelmRelease'),('helm.storage','HelmRelease')) OR (r.category=3 AND r.kind IN ('Deployment','StatefulSet','DaemonSet') AND r.app_name<>''))", resourceProjection},
	"helm":           {"resource_info", resourceActive + " AND r.kind='HelmRelease' AND r.api_group='helm.storage'", resourceProjection},
	"gitops":         {"resource_info", resourceActive + " AND (r.api_group,r.kind) IN (('argoproj.io','Application'),('kustomize.toolkit.fluxcd.io','Kustomization'),('helm.toolkit.fluxcd.io','HelmRelease'))", resourceProjection},
	"topology":       {"resource_info", resourceActive + " AND r.category=3", resourceProjection},
	"events":         {"resource_event", "", eventProjection},
	"timeline":       {"resource_change", "", changeProjection},
	"alerts":         {"alert_record", "", alertProjection},
	"active_alerts":  {"alert_record", "r.status=2", alertProjection},
	"history_alerts": {"alert_record", "r.status IN (3,4)", alertProjection},
}
