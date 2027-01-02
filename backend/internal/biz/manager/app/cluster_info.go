package app

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/projectscope"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"gorm.io/gen"
	"gorm.io/gen/field"
)

// ClusterInfoCase 提供集群概况查询。
type ClusterInfoCase struct {
	*biz.BaseCase
	clusterInfoRepo   *gendata.ClusterInfoRepository
	clusterStatusRepo *gendata.ClusterStatusRepository
}

// NewClusterInfoCase 创建集群查询业务。
func NewClusterInfoCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	clusterStatusRepo *gendata.ClusterStatusRepository,
) *ClusterInfoCase {
	return &ClusterInfoCase{
		BaseCase:          baseCase,
		clusterInfoRepo:   clusterInfoRepo,
		clusterStatusRepo: clusterStatusRepo,
	}
}

// ListCluster 查询当前用户可访问的集群概况。
func (s *ClusterInfoCase) ListCluster(ctx context.Context, req *appv1.ListClusterRequest) (*appv1.ListClusterResponse, error) {
	query, err := clusterQuery(ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped().As("c"), false)
	if err != nil {
		return nil, err
	}
	if req.GetClusterId() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("c.id=?", req.GetClusterId()))
	}
	return QueryClusterOverview(ctx, s.clusterStatusRepo, query)
}

// QueryClusterOverview 使用已应用授权范围的集群查询汇总集群监控状态。
func QueryClusterOverview(ctx context.Context, clusterStatusRepo *gendata.ClusterStatusRepository, query gen.Dao) (*appv1.ListClusterResponse, error) {
	items := make([]*appv1.ClusterOverview, 0)
	err := query.
		Select(field.NewUnsafeFieldRaw(`c.id, c.code, c.name, c.environment, c.region, c.auth_type,
        COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(s.summary, '$.cpu_request_percent')), 'null'), '') AS cpu_request_percent,
        COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(s.summary, '$.memory_request_percent')), 'null'), '') AS memory_request_percent,
		COALESCE(s.connection_status, 1) AS connection_status, COALESCE(s.health_status, 7) AS health_status,
		COALESCE(s.kube_version, '') AS kube_version,
        COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(s.summary, '$.cpu_usage_percent')), 'null'), '') AS cpu_usage_percent,
        COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(s.summary, '$.memory_usage_percent')), 'null'), '') AS memory_usage_percent,
        COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(s.summary, '$.cpu_capacity_millicores')), 'null'), '') AS cpu_capacity_millicores,
        COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(s.summary, '$.memory_capacity_bytes')), 'null'), '') AS memory_capacity_bytes, COALESCE(CAST(s.last_synced_at AS CHAR), '') AS observed_at,
		(SELECT COUNT(*) FROM resource_info r WHERE r.cluster_id=c.id AND r.tenant_id=c.tenant_id AND r.removed_at IS NULL AND r.api_group='' AND r.kind='Node') AS node_count,
		(SELECT COUNT(*) FROM resource_info r WHERE r.cluster_id=c.id AND r.tenant_id=c.tenant_id AND r.removed_at IS NULL AND r.api_group='' AND r.kind='Node' AND (JSON_UNQUOTE(JSON_EXTRACT(r.summary, '$.ready'))='true' OR (JSON_EXTRACT(r.summary, '$.ready') IS NULL AND r.health_status=1))) AS ready_node_count,
		(SELECT COUNT(*) FROM resource_info r WHERE r.cluster_id=c.id AND r.tenant_id=c.tenant_id AND r.removed_at IS NULL AND r.api_group='' AND r.kind='Pod') AS pod_count,
		(SELECT COUNT(*) FROM alert_record a WHERE a.cluster_id=c.id AND a.tenant_id=c.tenant_id AND a.status=2) AS active_alert_count,
		(SELECT COUNT(*) FROM resource_info r WHERE r.cluster_id=c.id AND r.tenant_id=c.tenant_id AND r.removed_at IS NULL AND r.api_group='' AND r.kind='Namespace') AS namespace_count,
		(SELECT COUNT(*) FROM resource_collection r WHERE r.cluster_id=c.id AND r.tenant_id=c.tenant_id) AS collection_total_count,
		(SELECT COUNT(*) FROM resource_collection r WHERE r.cluster_id=c.id AND r.tenant_id=c.tenant_id AND r.status=2) AS collection_synced_count`)).
		LeftJoin(clusterStatusRepo.Query(ctx).ClusterStatus.As("s"), field.NewUnsafeFieldRaw("s.cluster_id=c.id AND s.tenant_id=c.tenant_id")).Order(field.NewUnsafeFieldRaw("c.sort, c.id")).Scan(&items)
	if err != nil {
		return nil, err
	}
	return &appv1.ListClusterResponse{Clusters: items}, nil
}

// clusterQuery 在读取观测数据的同一条 SQL 内校验集群归属，历史查询允许查看退役集群。
func clusterQuery(ctx context.Context, baseCase *biz.BaseCase, query gen.Dao, includeRetired bool) (gen.Dao, error) {
	if !includeRetired {
		query = query.Where(field.NewUnsafeFieldRaw("c.status=1 AND c.deleted_at=0"))
	}
	return projectscope.Query(ctx, baseCase, query, "c")
}
