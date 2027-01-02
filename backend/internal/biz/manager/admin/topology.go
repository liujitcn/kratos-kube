package admin

import (
	"context"
	"strconv"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/projectscope"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"gorm.io/gen"
	"gorm.io/gen/field"
)

// TopologyCase 提供授权集群的结构拓扑查询。
type TopologyCase struct {
	*biz.BaseCase
	clusterInfoRepo  *data.ClusterInfoRepository
	resourceInfoRepo *data.ResourceInfoRepository
	resourceEdgeRepo *data.ResourceEdgeRepository
	checkpointRepo   *data.CollectorCheckpointRepository
	collectionRepo   *data.ResourceCollectionRepository
}

// NewTopologyCase 创建结构拓扑查询用例。
func NewTopologyCase(baseCase *biz.BaseCase, clusterInfoRepo *data.ClusterInfoRepository, resourceInfoRepo *data.ResourceInfoRepository, resourceEdgeRepo *data.ResourceEdgeRepository, checkpointRepo *data.CollectorCheckpointRepository, collectionRepo *data.ResourceCollectionRepository) *TopologyCase {
	return &TopologyCase{BaseCase: baseCase, clusterInfoRepo: clusterInfoRepo, resourceInfoRepo: resourceInfoRepo, resourceEdgeRepo: resourceEdgeRepo, checkpointRepo: checkpointRepo, collectionRepo: collectionRepo}
}

// GetTopology 查询当前用户可访问集群的结构拓扑。
func (s *TopologyCase) GetTopology(ctx context.Context, req *adminv1.GetTopologyRequest) (*adminv1.GetTopologyResponse, error) {
	clusterID, err := strconv.ParseInt(req.GetClusterId(), 10, 64)
	if err != nil || clusterID <= 0 {
		return nil, errorsx.InvalidArgument("集群ID必须为有效正整数")
	}
	var query gen.Dao
	query, err = projectscope.Query(ctx, s.BaseCase, s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).Unscoped().As("c").Where(field.NewUnsafeFieldRaw("c.id=? AND c.status=1 AND c.deleted_at=0", clusterID)), "c")
	if err != nil {
		return nil, err
	}
	var scope topologyScope
	err = query.Select(field.NewUnsafeFieldRaw("c.tenant_id,c.project_id,c.id AS cluster_id")).Scan(&scope)
	if err != nil {
		return nil, err
	}
	if scope.ClusterID == 0 {
		return nil, errorsx.ResourceNotFound("集群不存在或无访问权限")
	}
	if s.resourceInfoRepo == nil || s.resourceEdgeRepo == nil || s.checkpointRepo == nil || s.collectionRepo == nil {
		return &adminv1.GetTopologyResponse{Coverage: topologyCoverage(false, false, false, "insight_store_unavailable")}, nil
	}
	maxItems := int(req.GetMaxItems())
	if maxItems == 0 {
		maxItems = 200
	}
	maxItems = min(max(maxItems, 1), 500)
	edgeQuery := s.resourceEdgeRepo.Query(ctx).ResourceEdge.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND valid_to IS NULL", scope.TenantID, scope.ProjectID, scope.ClusterID))
	if req.GetResourceUid() != "" {
		edgeQuery = edgeQuery.Where(field.NewUnsafeFieldRaw("(from_uid=? OR to_uid=?)", req.GetResourceUid(), req.GetResourceUid()))
	}
	var edges []*models.ResourceEdge
	edges, err = edgeQuery.Order(field.NewUnsafeFieldRaw("observed_at DESC, id DESC")).Limit(maxItems + 1).Find()
	if err != nil {
		return nil, err
	}
	truncated := len(edges) > maxItems
	if truncated {
		edges = edges[:maxItems]
	}
	uids := make([]string, 0, len(edges)*2+1)
	seenUID := make(map[string]struct{}, len(edges)*2+1)
	appendUID := func(uid string) {
		if uid == "" {
			return
		}
		if _, ok := seenUID[uid]; ok {
			return
		}
		seenUID[uid] = struct{}{}
		uids = append(uids, uid)
	}
	appendUID(req.GetResourceUid())
	for _, edge := range edges {
		appendUID(edge.FromUID)
		appendUID(edge.ToUID)
	}
	var nodes []topologyNode
	if len(uids) > 0 {
		nodeQuery := s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=? AND removed_at IS NULL AND uid IN ?", scope.TenantID, scope.ClusterID, uids))
		err = nodeQuery.Select(field.NewUnsafeFieldRaw("id,uid,api_group,kind,namespace,name,health_status,health_reason,observed_at")).Scan(&nodes)
		if err != nil {
			return nil, err
		}
	}
	limitedBy := ""
	rbacWithheld := false
	checkpointQuery := s.checkpointRepo.Query(ctx).CollectorCheckpoint.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=? AND kind <> ?", scope.TenantID, scope.ProjectID, scope.ClusterID, "__cluster__"))
	var checkpointStatuses []struct {
		Status          string
		ResourceVersion string
	}
	err = checkpointQuery.Select(field.NewUnsafeFieldRaw("status,resource_version")).Scan(&checkpointStatuses)
	if err != nil {
		return nil, err
	}
	if len(checkpointStatuses) == 0 {
		limitedBy = "collector_not_initialized"
	}
	for _, checkpoint := range checkpointStatuses {
		switch {
		case checkpoint.Status == "permission_denied":
			rbacWithheld = true
		case checkpoint.Status == "interrupted":
			limitedBy = "interrupted"
		case limitedBy == "" && (checkpoint.ResourceVersion == "" || (checkpoint.Status != "ready" && checkpoint.Status != "deleted")):
			limitedBy = "resync_required"
		}
	}
	collectionQuery := s.collectionRepo.Query(ctx).ResourceCollection.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=? AND status=4", scope.TenantID, scope.ClusterID))
	var withheldCount int64
	withheldCount, err = collectionQuery.Count()
	if err != nil {
		return nil, err
	}
	rbacWithheld = rbacWithheld || withheldCount > 0
	switch {
	case rbacWithheld:
		limitedBy = "permission_denied"
	case limitedBy == "" && len(nodes) < len(uids):
		limitedBy = "resource_projection_missing"
	case limitedBy == "" && truncated:
		limitedBy = "max_items"
	}
	generatedAt := time.Now().UTC().Format(time.RFC3339Nano)
	response := &adminv1.GetTopologyResponse{Coverage: topologyCoverage(limitedBy == "", rbacWithheld, truncated, limitedBy), GeneratedAt: generatedAt}
	response.Coverage.GeneratedAt = generatedAt
	for _, node := range nodes {
		response.Nodes = append(response.Nodes, &adminv1.TopologyNode{Id: strconv.FormatInt(node.ID, 10), Uid: node.UID, ApiGroup: node.APIGroup, Kind: node.Kind, Namespace: node.Namespace, Name: node.Name, HealthStatus: commonv1.HealthStatus(node.HealthStatus), HealthReason: node.HealthReason, ObservedAt: node.ObservedAt.UTC().Format(time.RFC3339Nano)})
	}
	for _, edge := range edges {
		response.Edges = append(response.Edges, &adminv1.TopologyEdge{FromUid: edge.FromUID, ToUid: edge.ToUID, RelationType: edge.RelationType, Source: edge.Source, Confidence: edge.Confidence, ObservedAt: edge.ObservedAt.UTC().Format(time.RFC3339Nano), CoverageStatus: edge.CoverageStatus})
	}
	return response, nil
}

type topologyScope struct {
	TenantID  int64
	ProjectID int64
	ClusterID int64
}

type topologyNode struct {
	ID           int64
	UID          string
	APIGroup     string
	Kind         string
	Namespace    string
	Name         string
	HealthStatus int32
	HealthReason string
	ObservedAt   time.Time
}

// topologyCoverage 将数据层覆盖状态转换为管理端协议。
func topologyCoverage(complete, rbacWithheld, truncated bool, limitedBy string) *adminv1.TopologyCoverage {
	return &adminv1.TopologyCoverage{Complete: complete, RbacWithheld: rbacWithheld, Truncated: truncated, LimitedBy: limitedBy}
}
