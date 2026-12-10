package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"gorm.io/gen/field"
)

// ResourceInfoCase 提供resource_info业务查询。
type ResourceInfoCase struct {
	*biz.BaseCase
	clusterInfoRepo  *gendata.ClusterInfoRepository
	resourceInfoRepo *gendata.ResourceInfoRepository
	monitor          *task.MonitorTask
}

// NewResourceInfoCase 创建业务查询。
func NewResourceInfoCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	resourceInfoRepo *gendata.ResourceInfoRepository,
	monitor *task.MonitorTask,
) *ResourceInfoCase {
	return &ResourceInfoCase{
		BaseCase:         baseCase,
		clusterInfoRepo:  clusterInfoRepo,
		resourceInfoRepo: resourceInfoRepo,
		monitor:          monitor,
	}
}

// OptionResourceNamespace 查询授权集群中曾观测到的命名空间名称。
func (s *ResourceInfoCase) OptionResourceNamespace(ctx context.Context, req *adminv1.OptionResourceNamespaceRequest) (*adminv1.OptionResourceNamespaceResponse, error) {
	spec := resourceinfoRead
	spec.includeRetired = true
	query, err := readQuery(ctx, s.BaseCase, new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, spec)
	if err != nil {
		return nil, err
	}
	if req.ClusterId != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.cluster_id=?", req.ClusterId))
	}
	if req.GetTenantId() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("r.tenant_id=?", req.GetTenantId()))
	}
	if req.GetProjectId() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("c.project_id=?", req.GetProjectId()))
	}
	response := &adminv1.OptionResourceNamespaceResponse{}
	err = query.Where(field.NewUnsafeFieldRaw("r.namespace<>'' OR (r.api_group='' AND r.kind='Namespace')")).Select(field.NewUnsafeFieldRaw("DISTINCT CASE WHEN r.api_group='' AND r.kind='Namespace' THEN r.name ELSE r.namespace END AS name")).Order(field.NewUnsafeFieldRaw("name")).Scan(&response.Items)
	if err != nil {
		return nil, err
	}
	return response, nil
}

// PageResourceInfo 分页查询授权记录。
func (s *ResourceInfoCase) PageResourceInfo(ctx context.Context, req *adminv1.PageResourceInfoRequest) (*adminv1.PageResourceInfoResponse, error) {
	rows, total, err := pageRows[adminv1.ResourceInfo](ctx, s.BaseCase, new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourceinfoRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, Category: req.Category, PageNum: req.PageNum, PageSize: req.PageSize, HealthStatuses: req.HealthStatuses, RelatedUid: req.RelatedUid, ApiGroup: req.ApiGroup, DeliveryView: req.DeliveryView, CertificateOnly: req.CertificateOnly, CertificateStatus: req.CertificateStatus, NodeReady: req.NodeReady, NodeSchedulable: req.NodeSchedulable, ApplicationDeploymentId: req.GetApplicationDeploymentId()})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageResourceInfoResponse{ResourceInfos: rows, Total: total}, nil
}

// GetResourceInfo 查询指定授权记录。
func (s *ResourceInfoCase) GetResourceInfo(ctx context.Context, req *adminv1.GetResourceInfoRequest) (*adminv1.ResourceInfo, error) {
	return getRow[adminv1.ResourceInfo](ctx, s.BaseCase, new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourceinfoRead, req.GetId())
}

// GetNamespaceStatistics 按授权命名空间统计当前集群已观测资源。
func (s *ResourceInfoCase) GetNamespaceStatistics(ctx context.Context, req *adminv1.GetNamespaceStatisticsRequest) (*adminv1.GetNamespaceStatisticsResponse, error) {
	row, err := s.GetResourceInfo(ctx, &adminv1.GetResourceInfoRequest{Id: req.Id})
	if err != nil {
		return nil, err
	}
	if row.Kind != "Namespace" || row.ApiGroup != "" || row.RemovedAt != "" {
		return nil, errorsx.InvalidArgument("仅支持活动命名空间的资源统计")
	}
	response := &adminv1.GetNamespaceStatisticsResponse{}
	err = new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped().Select(field.NewUnsafeFieldRaw("api_group, kind, COUNT(*) AS count")).Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=? AND namespace=? AND removed_at IS NULL", row.TenantId, row.ClusterId, row.Name)).Group(field.NewUnsafeFieldRaw("api_group, kind")).Order(field.NewUnsafeFieldRaw("kind, api_group")).Scan(&response.Items)
	if err != nil {
		return nil, err
	}
	return response, nil
}

// ReadResourceManifest 查询授权并仍然活动的资源脱敏清单。
func (s *ResourceInfoCase) ReadResourceManifest(ctx context.Context, req *adminv1.ReadResourceManifestRequest) (*adminv1.ReadResourceManifestResponse, error) {
	row, err := s.GetResourceInfo(ctx, &adminv1.GetResourceInfoRequest{Id: req.Id})
	if err != nil {
		return nil, err
	}
	if row.RemovedAt != "" {
		return nil, errorsx.InvalidArgument("资源当前无法读取实时清单")
	}
	var clusterID int64
	clusterID, err = positiveID(row.ClusterId)
	if err != nil {
		return nil, err
	}
	var manifest task.ResourceManifest
	manifest, err = s.monitor.ReadResourceManifest(ctx, task.ManifestTarget{ClusterID: clusterID, Group: row.ApiGroup, Version: row.ApiVersion, Resource: row.ApiResource, Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, UID: row.Uid})
	if err != nil {
		return nil, err
	}
	response := &adminv1.ReadResourceManifestResponse{Yaml: manifest.YAML, ServedVersions: manifest.Versions, Scope: manifest.Scope, ResourceGroup: manifest.Group, ResourceKind: manifest.Kind, HelmValuesYaml: manifest.HelmValuesYAML, HelmRevision: manifest.HelmRevision}
	for _, key := range manifest.Keys {
		response.ConfigKeys = append(response.ConfigKeys, &adminv1.ResourceConfigKey{Key: key.Key, Source: key.Source})
	}
	for _, field := range manifest.Fields {
		response.SchemaFields = append(response.SchemaFields, &adminv1.ResourceSchemaField{Version: field.Version, Field: field.Field, Type: field.Type})
	}
	return response, nil
}

// CompareResources 比较两个独立授权且活动的核心资源。
func (s *ResourceInfoCase) CompareResources(ctx context.Context, req *adminv1.CompareResourcesRequest) (*adminv1.CompareResourcesResponse, error) {
	var targets []task.CompareTarget
	for _, id := range []string{req.LeftId, req.RightId} {
		row, err := s.GetResourceInfo(ctx, &adminv1.GetResourceInfoRequest{Id: id})
		if err != nil {
			return nil, err
		}
		if row.ApiGroup != "" || row.RemovedAt != "" || (row.Kind != "ConfigMap" && row.Kind != "Service") {
			return nil, errorsx.InvalidArgument("仅支持活动的 ConfigMap 或 Service")
		}
		var clusterID int64
		clusterID, err = positiveID(row.ClusterId)
		if err != nil {
			return nil, err
		}
		targets = append(targets, task.CompareTarget{ClusterID: clusterID, Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, UID: row.Uid})
	}
	if targets[0].Kind != targets[1].Kind {
		return nil, errorsx.InvalidArgument("资源类型不一致")
	}
	differences, err := s.monitor.CompareResources(ctx, targets[0], targets[1])
	if err != nil {
		return nil, err
	}
	response := &adminv1.CompareResourcesResponse{}
	for _, item := range differences {
		response.Items = append(response.Items, &adminv1.ResourceDifference{Field: item.Field, Left: item.Left, Right: item.Right, Change: item.Change})
	}
	return response, nil
}

// ReadPodLog 按项目权限和资源 UID 查询 Pod 有限日志快照。
func (s *ResourceInfoCase) ReadPodLog(ctx context.Context, req *adminv1.ReadPodLogRequest) (*adminv1.ReadPodLogResponse, error) {
	row, err := s.GetResourceInfo(ctx, &adminv1.GetResourceInfoRequest{Id: req.Id})
	if err != nil {
		return nil, err
	}
	if row.Kind != "Pod" || row.ApiGroup != "" || row.RemovedAt != "" {
		return nil, errorsx.InvalidArgument("仅支持活动 Pod 的日志查询")
	}
	var clusterID int64
	clusterID, err = positiveID(row.ClusterId)
	if err != nil {
		return nil, err
	}
	var containers []string
	var container, text string
	var truncated bool
	containers, container, text, truncated, err = s.monitor.ReadPodLog(ctx, clusterID, row.Namespace, row.Name, row.Uid, req.Container, req.GetPrevious())
	if err != nil {
		return nil, err
	}
	return &adminv1.ReadPodLogResponse{Containers: containers, Container: container, Text: text, Truncated: truncated}, nil
}

var resourceinfoRead = readSpec{
	table:      models.TableNameResourceInfo,
	project:    false,
	softDelete: false,
	filters:    []string{"tenant_id", "cluster_id", "kind", "namespace", "category", "health_statuses", "related_uid", "api_group", "delivery_view", "certificate_only", "node_ready", "node_schedulable", "application_deployment_id"},
	search:     []string{"name", "kind", "api_group"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  r.api_group,
  r.api_version,
  r.api_resource,
  r.kind,
  r.namespace,
  r.name,
  r.uid,
  r.resource_version,
  r.category,
  r.health_status,
  r.health_reason,
  r.health_message,
  r.app_name,
  COALESCE(CAST(r.labels AS CHAR),'') AS labels,
  COALESCE(CAST(r.summary AS CHAR),'') AS summary,
  COALESCE(CAST(r.object_created_at AS CHAR),'') AS object_created_at,
  COALESCE(CAST(r.observed_at AS CHAR),'') AS observed_at,
  COALESCE(CAST(r.removed_at AS CHAR),'') AS removed_at,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at`,
}
