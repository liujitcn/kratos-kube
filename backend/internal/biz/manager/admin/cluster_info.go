package admin

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/database/gorm"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/i18n"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"github.com/liujitcn/kube-kit/client"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gen"
	"gorm.io/gen/field"
	"gorm.io/gorm/clause"
	"k8s.io/apimachinery/pkg/version"
	"k8s.io/client-go/rest"
)

// ClusterInfoCase 提供cluster_info业务查询。
type ClusterInfoCase struct {
	*biz.BaseCase
	alertRecordRepo       *gendata.AlertRecordRepository
	clusterCredentialRepo *gendata.ClusterCredentialRepository
	clusterInfoRepo       *gendata.ClusterInfoRepository
	clusterStatusRepo     *gendata.ClusterStatusRepository
	tx                    gendata.Transaction
	platform              *data.PlatformReferences
}

// NewClusterInfoCase 创建业务查询。
func NewClusterInfoCase(
	baseCase *biz.BaseCase,
	alertRecordRepo *gendata.AlertRecordRepository,
	clusterCredentialRepo *gendata.ClusterCredentialRepository,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	clusterStatusRepo *gendata.ClusterStatusRepository,
	tx gendata.Transaction,
	platform *data.PlatformReferences,
) *ClusterInfoCase {
	return &ClusterInfoCase{
		BaseCase:              baseCase,
		alertRecordRepo:       alertRecordRepo,
		clusterCredentialRepo: clusterCredentialRepo,
		clusterInfoRepo:       clusterInfoRepo,
		clusterStatusRepo:     clusterStatusRepo,
		tx:                    tx,
		platform:              platform,
	}
}

// OptionClusterInfo 查询项目范围内的集群选项，供实时及历史记录筛选。
func (s *ClusterInfoCase) OptionClusterInfo(ctx context.Context) (*adminv1.OptionClusterInfoResponse, error) {
	query, err := projectQuery(ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped().As("c"), "c")
	if err != nil {
		return nil, err
	}
	response := &adminv1.OptionClusterInfoResponse{}
	err = query.Select(field.NewUnsafeFieldRaw("CAST(c.id AS CHAR) AS id, c.name, CAST(c.tenant_id AS CHAR) AS tenant_id, CAST(c.project_id AS CHAR) AS project_id")).Order(field.NewUnsafeFieldRaw("c.name, c.id")).Scan(&response.Items)
	if err != nil {
		return nil, err
	}
	return response, nil
}

// PageClusterInfo 分页查询授权记录。
func (s *ClusterInfoCase) PageClusterInfo(ctx context.Context, req *adminv1.PageClusterInfoRequest) (*adminv1.PageClusterInfoResponse, error) {
	rows, total, err := pageRows[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), nil, clusterinfoRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Keyword: req.Keyword, Status: req.Status, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return &adminv1.PageClusterInfoResponse{ClusterInfos: rows, Total: total}, nil
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Id)
	}
	var query gen.Dao
	query, err = projectQuery(ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped().As("c").Where(field.NewUnsafeFieldRaw("c.id IN ? AND c.deleted_at=0", ids)), "c")
	if err != nil {
		return nil, err
	}
	var overview *appv1.ListClusterResponse
	overview, err = app.QueryClusterOverview(ctx, s.clusterStatusRepo, query)
	if err != nil {
		return nil, err
	}
	return &adminv1.PageClusterInfoResponse{ClusterInfos: rows, Total: total, Overviews: overview.Clusters}, nil
}

// ListClusterOverview 查询启用集群的监控汇总信息。
func (s *ClusterInfoCase) ListClusterOverview(ctx context.Context, req *adminv1.ListClusterOverviewRequest) (*adminv1.ListClusterOverviewResponse, error) {
	query, err := projectQuery(ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped().As("c").Where(field.NewUnsafeFieldRaw("c.status=1 AND c.deleted_at=0")), "c")
	if err != nil {
		return nil, err
	}
	if req.GetClusterId() != "" {
		query = query.Where(field.NewUnsafeFieldRaw("c.id=?", req.GetClusterId()))
	}
	var overview *appv1.ListClusterResponse
	overview, err = app.QueryClusterOverview(ctx, s.clusterStatusRepo, query)
	if err != nil {
		return nil, err
	}
	return &adminv1.ListClusterOverviewResponse{Clusters: overview.Clusters}, nil
}

// GetClusterInfo 查询指定授权记录。
func (s *ClusterInfoCase) GetClusterInfo(ctx context.Context, req *adminv1.GetClusterInfoRequest) (*adminv1.ClusterInfo, error) {
	return getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), nil, clusterinfoRead, req.GetId())
}

// SaveClusterInfo 新增或更新项目集群纳管配置。
func (s *ClusterInfoCase) SaveClusterInfo(ctx context.Context, req *adminv1.SaveClusterInfoRequest) (*adminv1.ClusterInfo, error) {
	identity, tenantID, projectID, err := authorizeProject(ctx, s.BaseCase, s.platform, req.TenantId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	var code, name string
	code, name, err = s.platform.GetProjectIdentity(ctx, tenantID, projectID)
	if err != nil {
		return nil, err
	}
	if len([]rune(req.Environment)) > 32 || len([]rune(req.Region)) > 100 || len([]rune(req.ContextName)) > 253 || len([]rune(req.Remark)) > 500 || req.Status < 1 || req.Status > 2 || req.AuthType < 1 || req.AuthType > 2 || req.EventRetentionDays <= 0 || req.ChangeRetentionDays <= 0 {
		return nil, errorsx.InvalidArgument("集群配置无效")
	}
	var labels any
	labels, err = optionalJSON(req.Labels)
	if err != nil {
		return nil, err
	}
	if req.AuthType == 2 && (!isPlatformAdmin(identity) || req.CredentialId != "") {
		return nil, errorsx.PermissionDenied("集群内配置仅允许平台管理员设置，且无需凭据")
	}
	id := req.Id
	owner := map[string]any{"tenant_id": tenantID, "project_id": projectID}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		if id == "" {
			var count int64
			count, err = new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped().Where(field.NewUnsafeFieldRaw("project_id=? AND deleted_at=0", projectID)).Count()
			if err != nil {
				return err
			}
			if count != 0 {
				return errorsx.Conflict("该集群已有接入配置，请编辑现有配置")
			}
		}
		var config *rest.Config
		var credentialID any
		var credentialNumber int64
		if req.AuthType == 1 {
			var row *models.ClusterCredential
			row, err = loadCredential(ctx, s.clusterCredentialRepo, tenantID, projectID, req.CredentialId, 1)
			if err != nil {
				return err
			}
			var raw string
			raw, err = decryptCredential(ctx, row)
			if err != nil {
				return errorsx.InvalidArgument("凭据无法解密")
			}
			config, err = task.KubeconfigConnection([]byte(raw), req.ContextName)
			if err != nil {
				return errorsx.InvalidArgument("集群配置或上下文无效")
			}
			credentialID = row.ID
			credentialNumber = row.ID
		} else {
			config, err = client.InCluster()
			if err != nil {
				return errorsx.InvalidArgument("当前环境未提供集群内配置")
			}
		}
		if id != "" {
			var current models.ClusterInfo
			err = data.TakeProjection(new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped().Where(ownerConditions(owner)...).Where(field.NewUnsafeFieldRaw("id=? AND deleted_at=0", id)).Clauses(clause.Locking{Strength: "UPDATE"}), &current)
			if err != nil {
				return err
			}
			if current.ClusterUID != "" && (current.CredentialID != credentialNumber || current.AuthType != int32(req.AuthType) || current.ContextName != req.ContextName || current.APIServer != config.Host) {
				verifyCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
				var kube *client.Client
				kube, err = client.New(config)
				if err != nil {
					return errorsx.InvalidArgument("无法创建集群客户端")
				}
				var uid string
				uid, err = task.ClusterIdentity(verifyCtx, kube)
				if err != nil || uid != current.ClusterUID {
					return errorsx.InvalidArgument("无法验证原集群身份，请检查凭据或重新登记集群")
				}
			}
		}
		id, err = saveConfig(new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), id, owner, map[string]any{"code": code, "name": name, "environment": req.Environment, "region": req.Region, "auth_type": req.AuthType, "credential_id": credentialID, "context_name": req.ContextName, "api_server": config.Host, "labels": labels, "event_retention_days": req.EventRetentionDays, "change_retention_days": req.ChangeRetentionDays, "remark": req.Remark, "sort": req.Sort, "status": req.Status}, identity.UserId)
		if err != nil {
			return err
		}
		if req.Status == 2 {
			return s.terminateClusterAlerts(ctx, tenantID, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetClusterInfo(ctx, &adminv1.GetClusterInfoRequest{Id: id})
}

// TestClusterConnection 验证项目授权、连接配置和实际集群身份。
func (s *ClusterInfoCase) TestClusterConnection(ctx context.Context, req *adminv1.TestClusterConnectionRequest) (*adminv1.TestClusterConnectionResponse, error) {
	row, err := s.GetClusterInfo(ctx, &adminv1.GetClusterInfoRequest{Id: req.Id})
	if err != nil {
		return nil, err
	}
	var tenantID, projectID int64
	tenantID, err = positiveID(row.TenantId)
	if err != nil {
		return nil, err
	}
	projectID, err = positiveID(row.ProjectId)
	if err != nil {
		return nil, err
	}
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var config *rest.Config
	if row.AuthType == 1 {
		var credential *models.ClusterCredential
		credential, err = loadCredential(ctx, s.clusterCredentialRepo, tenantID, projectID, row.CredentialId, 1)
		if err != nil {
			return &adminv1.TestClusterConnectionResponse{ConnectionStatus: 4, ErrorMessage: i18n.Localize(ctx, "集群凭据不可用")}, nil
		}
		var raw string
		raw, err = decryptCredential(ctx, credential)
		if err == nil {
			config, err = task.KubeconfigConnection([]byte(raw), row.ContextName)
		}
	} else {
		config, err = client.InCluster()
	}
	if err != nil {
		return &adminv1.TestClusterConnectionResponse{ConnectionStatus: 4, ErrorMessage: i18n.Localize(ctx, "无法解析集群连接配置")}, nil
	}
	config.Timeout = 10 * time.Second
	var kube *client.Client
	kube, err = client.New(config)
	if err != nil {
		return &adminv1.TestClusterConnectionResponse{ConnectionStatus: 3, ErrorMessage: i18n.Localize(ctx, "无法创建集群客户端")}, nil
	}
	var info *version.Info
	info, err = kube.Version()
	if err != nil {
		return &adminv1.TestClusterConnectionResponse{ConnectionStatus: 3, ErrorMessage: i18n.Localize(ctx, "集群 API 不可用")}, nil
	}
	var uid string
	uid, err = task.ClusterIdentity(ctx, kube)
	if err != nil {
		return &adminv1.TestClusterConnectionResponse{ConnectionStatus: 3, ErrorMessage: i18n.Localize(ctx, err.Error())}, nil
	}
	if row.ClusterUid != "" && row.ClusterUid != uid {
		return &adminv1.TestClusterConnectionResponse{ConnectionStatus: 3, ErrorMessage: i18n.Localize(ctx, "实际集群身份不一致，请重新登记集群")}, nil
	}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		var current models.ClusterInfo
		err = data.TakeProjection(new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped().Where(field.NewUnsafeFieldRaw("id=? AND tenant_id=? AND project_id=? AND deleted_at=0", row.Id, row.TenantId, row.ProjectId)).Clauses(clause.Locking{Strength: "UPDATE"}), &current)
		if err != nil {
			return err
		}
		credentialID := ""
		if current.CredentialID != 0 {
			credentialID = strconv.FormatInt(current.CredentialID, 10)
		}
		if current.AuthType != int32(row.AuthType) || credentialID != row.CredentialId || current.ContextName != row.ContextName || current.APIServer != row.ApiServer {
			return errorsx.InvalidArgument("集群连接已经更新，请刷新后重试")
		}
		if current.ClusterUID != "" && current.ClusterUID != uid {
			return errorsx.InvalidArgument("实际集群身份不一致")
		}
		clusterQuery := s.clusterInfoRepo.Query(ctx).ClusterInfo
		_, err = clusterQuery.WithContext(ctx).Where(clusterQuery.ID.Eq(current.ID)).UpdateColumn(clusterQuery.ClusterUID, uid)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.TestClusterConnectionResponse{ConnectionStatus: 2, KubeVersion: info.GitVersion, ClusterUid: uid}, nil
}

// DeleteClusterInfo 软删除集群纳管配置，保留历史观测记录。
func (s *ClusterInfoCase) DeleteClusterInfo(ctx context.Context, req *adminv1.DeleteClusterInfoRequest) (*emptypb.Empty, error) {
	row, err := s.GetClusterInfo(ctx, &adminv1.GetClusterInfoRequest{Id: req.Id})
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
		err = deleteConfig(new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), req.Id, map[string]any{"tenant_id": tenantID, "project_id": projectID}, identity.UserId)
		if err != nil {
			return err
		}
		return s.terminateClusterAlerts(ctx, tenantID, req.Id)
	})
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

var clusterinfoRead = readSpec{
	table:      models.TableNameClusterInfo,
	project:    true,
	softDelete: true,
	filters:    []string{"tenant_id", "project_id", "status"},
	search:     []string{"name", "code"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.project_id AS CHAR),'') AS project_id,
  r.code,
  r.name,
  r.environment,
  r.region,
  r.auth_type,
  COALESCE(CAST(r.credential_id AS CHAR),'') AS credential_id,
  r.context_name,
  r.api_server,
  COALESCE(CAST(r.cluster_uid AS CHAR),'') AS cluster_uid,
  COALESCE(CAST(r.labels AS CHAR),'') AS labels,
  r.event_retention_days,
  r.change_retention_days,
  r.remark,
  r.sort,
  r.status,
  COALESCE(CAST(r.created_by AS CHAR),'') AS created_by,
  COALESCE(CAST(r.updated_by AS CHAR),'') AS updated_by,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at,
  COALESCE(CAST(r.deleted_at AS CHAR),'') AS deleted_at`,
}

// terminateClusterAlerts 结束停用或退役集群的活动告警，并保留历史记录。
func (s *ClusterInfoCase) terminateClusterAlerts(ctx context.Context, tenantID int64, clusterID string) error {
	now := time.Now()
	_, err := new(s.alertRecordRepo.Query(ctx).AlertRecord.WithContext(ctx).DO).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=? AND active_key=1", tenantID, clusterID)).Updates(map[string]any{"status": 4, "active_key": nil, "closed_at": now, "updated_at": now})
	return err
}

// projectAllowed 验证目标项目是否在用户的授权范围内。
func projectAllowed(identity *authdata.UserTokenPayload, tenant, project int64) bool {
	if identity.UserId <= 0 {
		return false
	}
	if isPlatformAdmin(identity) {
		return true
	}
	for _, scope := range identity.TenantProjects {
		if scope.TenantId == tenant && (slices.Contains(scope.ProjectId, int64(0)) || slices.Contains(scope.ProjectId, project)) {
			return true
		}
	}
	return false
}

// projectQuery 将认证声明中的租户项目权限转换成数据库查询条件。
func projectQuery(ctx context.Context, baseCase *biz.BaseCase, query gen.Dao, alias string) (gen.Dao, error) {
	identity, err := baseCase.GetAuthInfo(ctx)
	if err != nil || identity == nil || identity.UserId <= 0 {
		return nil, errorsx.Unauthenticated("用户认证失败")
	}
	query = query.Where(field.NewUnsafeFieldRaw(data.ActiveProjectCondition(alias)))
	if isPlatformAdmin(identity) {
		return query, nil
	}
	conditions := []field.Expr{field.NewUnsafeFieldRaw("1=0")}
	for _, scope := range identity.TenantProjects {
		if slices.Contains(scope.ProjectId, int64(0)) {
			conditions = append(conditions, field.NewUnsafeFieldRaw(alias+".tenant_id=?", scope.TenantId))
		} else if len(scope.ProjectId) > 0 {
			conditions = append(conditions, field.NewUnsafeFieldRaw(alias+".tenant_id=? AND "+alias+".project_id IN ?", scope.TenantId, scope.ProjectId))
		}
	}
	return query.Where(field.Or(conditions...)), nil
}

// isPlatformAdmin 判断底座平台管理角色。
func isPlatformAdmin(identity *authdata.UserTokenPayload) bool {
	return identity.TenantCode == gorm.DefaultTenantCode && (identity.RoleCode == "super" || identity.RoleCode == "admin")
}

// pageFilter 描述内部业务表分页筛选条件。
type pageFilter struct {
	TenantId                string
	ProjectId               string
	ClusterId               string
	Namespace               *string
	Kind                    string
	Keyword                 string
	Status                  *int32
	Category                *int32
	AssessmentId            string
	AlertId                 string
	PageNum                 int64
	PageSize                int64
	HealthStatuses          []int32
	ResourceUid             string
	RelatedUid              string
	Severity                *int32
	ApiGroup                string
	EventType               *int32
	DeliveryView            string
	CertificateOnly         bool
	CertificateStatus       string
	NodeReady               string
	NodeSchedulable         string
	ApplicationDeploymentId string
}

// readSpec 定义业务表投影、归属及支持的筛选条件。
type readSpec struct {
	table, projection string
	project           bool
	softDelete        bool
	includeRetired    bool
	filters           []string
	search            []string
}

// readQuery 按业务表的归属关系应用项目权限。
func readQuery(ctx context.Context, baseCase *biz.BaseCase, dao gen.Dao, clusterInfoRepo *gendata.ClusterInfoRepository, spec readSpec) (gen.Dao, error) {
	query := dao.As("r")
	alias := "r"
	if !spec.project {
		query = query.Join(clusterInfoRepo.Query(ctx).ClusterInfo.As("c"), field.NewUnsafeFieldRaw("c.id=r.cluster_id AND c.tenant_id=r.tenant_id"))
		if !spec.includeRetired {
			query = query.Where(field.NewUnsafeFieldRaw("c.deleted_at=0"))
		}
		alias = "c"
	}
	if spec.softDelete {
		query = query.Where(field.NewUnsafeFieldRaw("r.deleted_at=0"))
	}
	return projectQuery(ctx, baseCase, query, alias)
}

// pageRows 查询业务表的分页数据。
func pageRows[T any](ctx context.Context, baseCase *biz.BaseCase, dao gen.Dao, clusterInfoRepo *gendata.ClusterInfoRepository, spec readSpec, req pageFilter) ([]*T, int64, error) {
	query, err := readQuery(ctx, baseCase, dao, clusterInfoRepo, spec)
	if err != nil {
		return nil, 0, err
	}
	for _, filter := range spec.filters {
		switch filter {
		case "tenant_id":
			if req.TenantId != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.tenant_id=?", req.TenantId))
			}
		case "project_id":
			if req.ProjectId != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.project_id=?", req.ProjectId))
			}
		case "cluster_id":
			if req.ClusterId != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.cluster_id=?", req.ClusterId))
			}
		case "namespace":
			if req.Namespace != nil {
				query = query.Where(field.NewUnsafeFieldRaw("r.namespace=?", *req.Namespace))
			}
		case "kind":
			if req.Kind != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.kind=?", req.Kind))
			}
		case "status":
			if req.Status != nil {
				query = query.Where(field.NewUnsafeFieldRaw("r.status=?", *req.Status))
			}
		case "category":
			if req.Category != nil {
				query = query.Where(field.NewUnsafeFieldRaw("r.category=?", *req.Category))
			}
		case "assessment_id":
			if req.AssessmentId != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.assessment_id=?", req.AssessmentId))
			}
		case "health_statuses":
			if len(req.HealthStatuses) > 0 {
				query = query.Where(field.NewUnsafeFieldRaw("r.health_status IN ?", req.HealthStatuses))
			}
		case "severity":
			if req.Severity != nil {
				query = query.Where(field.NewUnsafeFieldRaw("r.severity=?", *req.Severity))
			}
		case "event_type":
			if req.EventType != nil {
				query = query.Where(field.NewUnsafeFieldRaw("r.event_type=?", *req.EventType))
			}
		case "api_group":
			if req.ApiGroup != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.api_group=?", req.ApiGroup))
			}
		case "resource_uid":
			if req.ResourceUid != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.resource_uid=?", req.ResourceUid))
			}
		case "node_ready":
			if req.NodeReady != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.api_group='' AND r.kind='Node' AND JSON_UNQUOTE(JSON_EXTRACT(r.summary,'$.ready'))=?", req.NodeReady))
			}
		case "node_schedulable":
			if req.NodeSchedulable != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.api_group='' AND r.kind='Node' AND JSON_UNQUOTE(JSON_EXTRACT(r.summary,'$.schedulable'))=?", req.NodeSchedulable))
			}
		case "certificate_only":
			if req.CertificateOnly {
				query = query.Where(field.NewUnsafeFieldRaw("((r.kind='Certificate' AND r.api_group='cert-manager.io') OR (r.api_group='' AND r.kind='Secret' AND JSON_UNQUOTE(JSON_EXTRACT(r.summary,'$.type'))='kubernetes.io/tls'))"))
				const deadline = "STR_TO_DATE(SUBSTRING(JSON_UNQUOTE(JSON_EXTRACT(r.summary,'$.certificate_not_after')),1,19),'%Y-%m-%dT%H:%i:%s')"
				switch req.CertificateStatus {
				case "":
				case "unknown":
					query = query.Where(field.NewUnsafeFieldRaw(deadline + " IS NULL"))
				case "expired":
					query = query.Where(field.NewUnsafeFieldRaw(deadline + " <= UTC_TIMESTAMP()"))
				case "expiring":
					query = query.Where(field.NewUnsafeFieldRaw(deadline + " > UTC_TIMESTAMP() AND " + deadline + " <= DATE_ADD(UTC_TIMESTAMP(), INTERVAL 30 DAY)"))
				case "valid":
					query = query.Where(field.NewUnsafeFieldRaw(deadline + " > DATE_ADD(UTC_TIMESTAMP(), INTERVAL 30 DAY)"))
				default:
					return nil, 0, errorsx.InvalidArgument("未知证书状态")
				}
			}
		case "application_deployment_id":
			if req.ApplicationDeploymentId != "" {
				if req.ClusterId == "" || req.Namespace == nil || *req.Namespace == "" {
					return nil, 0, errorsx.InvalidArgument("应用部署资源查询必须指定集群和命名空间")
				}
				query = query.Where(field.NewUnsafeFieldRaw("r.removed_at IS NULL AND JSON_UNQUOTE(JSON_EXTRACT(r.labels,'$.\"kratos-kube.io/deployment-id\"'))=?", req.ApplicationDeploymentId))
			}
		case "delivery_view":
			switch req.DeliveryView {
			case "":
			case "all":
				query = query.Where(field.NewUnsafeFieldRaw("((r.api_group,r.kind) IN (('argoproj.io','Application'),('kustomize.toolkit.fluxcd.io','Kustomization'),('helm.toolkit.fluxcd.io','HelmRelease'),('helm.storage','HelmRelease')) OR (r.category=3 AND r.kind IN ('Deployment','StatefulSet','DaemonSet') AND r.app_name<>''))"))
			case "helm":
				query = query.Where(field.NewUnsafeFieldRaw("r.kind='HelmRelease' AND r.api_group='helm.storage'"))
			case "gitops":
				query = query.Where(field.NewUnsafeFieldRaw("(r.api_group,r.kind) IN (('argoproj.io','Application'),('kustomize.toolkit.fluxcd.io','Kustomization'),('helm.toolkit.fluxcd.io','HelmRelease'))"))
			case "manifest":
				query = query.Where(field.NewUnsafeFieldRaw("r.category=3 AND r.kind IN ('Deployment','StatefulSet','DaemonSet') AND r.app_name<>'' AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.summary,'$.helm_release')),'')=''"))
			default:
				return nil, 0, errorsx.InvalidArgument("未知应用交付视图")
			}
		case "related_uid":
			if req.RelatedUid != "" {
				if req.ClusterId == "" {
					return nil, 0, errorsx.InvalidArgument("关联查询必须指定集群")
				}
				query = query.Where(field.NewUnsafeFieldRaw(`r.uid<>? AND (JSON_CONTAINS(r.summary,JSON_QUOTE(?),'$.ancestor_uids') OR JSON_CONTAINS(r.summary,JSON_QUOTE(?),'$.related_uids') OR EXISTS (SELECT 1 FROM resource_info parent WHERE parent.uid=? AND parent.cluster_id=r.cluster_id AND parent.tenant_id=r.tenant_id AND parent.removed_at IS NULL AND parent.api_group='helm.storage' AND JSON_UNQUOTE(JSON_EXTRACT(r.summary,'$.helm_release'))=parent.name AND JSON_UNQUOTE(JSON_EXTRACT(r.summary,'$.helm_namespace'))=parent.namespace))`, req.RelatedUid, req.RelatedUid, req.RelatedUid, req.RelatedUid))
			}
		case "alert_id":
			if req.AlertId != "" {
				query = query.Where(field.NewUnsafeFieldRaw("r.alert_id=?", req.AlertId))
			}
		}
	}
	if req.ClusterId != "" && spec.table == "cluster_info" {
		query = query.Where(field.NewUnsafeFieldRaw("r.id=?", req.ClusterId))
	}
	if req.ProjectId != "" && !spec.project {
		query = query.Where(field.NewUnsafeFieldRaw("c.project_id=?", req.ProjectId))
	}
	if spec.table == "resource_info" {
		query = query.Where(field.NewUnsafeFieldRaw("r.removed_at IS NULL"))
	}
	if req.Keyword != "" && len(spec.search) > 0 {
		fields := make([]string, 0, len(spec.search))
		values := make([]any, 0, len(spec.search))
		for _, column := range spec.search {
			fields = append(fields, "r."+column+" LIKE ?")
			values = append(values, "%"+req.Keyword+"%")
		}
		query = query.Where(field.NewUnsafeFieldRaw("("+strings.Join(fields, " OR ")+")", values...))
	}
	var total int64
	total, err = query.Count()
	if err != nil {
		return nil, 0, err
	}
	page := min(max(int(req.PageNum), 1), 100000)
	limit := int(req.PageSize)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows := make([]*T, 0)
	err = query.Select(field.NewUnsafeFieldRaw(spec.projection)).Order(field.NewUnsafeFieldRaw("r.id DESC")).Offset((page - 1) * limit).Limit(limit).Scan(&rows)
	if err != nil {
		return nil, 0, err
	}
	for _, row := range rows {
		localizeRow(ctx, row)
	}
	return rows, total, nil
}

// getRow 查询授权业务表中的指定记录。
func getRow[T any](ctx context.Context, baseCase *biz.BaseCase, dao gen.Dao, clusterInfoRepo *gendata.ClusterInfoRepository, spec readSpec, id string) (*T, error) {
	query, err := readQuery(ctx, baseCase, dao, clusterInfoRepo, spec)
	if err != nil {
		return nil, err
	}
	var rows []*T
	err = query.Select(field.NewUnsafeFieldRaw(spec.projection)).Where(field.NewUnsafeFieldRaw("r.id=?", id)).Limit(1).Scan(&rows)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errorsx.ResourceNotFound("记录不存在或无访问权限")
	}
	localizeRow(ctx, rows[0])
	return rows[0], nil
}

// localizeRow 只翻译平台写入的提示字段，不处理集群事件、用户备注等原始内容。
func localizeRow(ctx context.Context, row any) {
	switch value := row.(type) {
	case *adminv1.ClusterStatus:
		value.ErrorMessage = i18n.Localize(ctx, value.ErrorMessage)
	case *adminv1.ClusterDataSource:
		value.ErrorMessage = i18n.Localize(ctx, value.ErrorMessage)
	case *adminv1.ResourceCollection:
		value.ErrorMessage = i18n.Localize(ctx, value.ErrorMessage)
	case *adminv1.AssessmentTask:
		value.ErrorMessage = i18n.Localize(ctx, value.ErrorMessage)
	case *adminv1.AssessmentItem:
		if value.CheckCode == "REMOVED_API" {
			value.Message = i18n.LocalizeRemovedAPI(ctx, value.Message)
		} else if value.CheckCode == "NODE_VERSION_SKEW" {
			value.Message = i18n.Localize(ctx, value.Message)
		}
	case *adminv1.OperationRecord:
		value.ErrorMessage = i18n.Localize(ctx, value.ErrorMessage)
		value.Result = localizeOperationResult(ctx, value.Result)
	}
}
