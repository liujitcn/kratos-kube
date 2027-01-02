package admin

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/datasource"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/projectscope"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kube-kit/cost"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gen/field"
)

// ClusterDataSourceCase 提供cluster_data_source业务查询。
type ClusterDataSourceCase struct {
	*biz.BaseCase
	clusterCredentialRepo *gendata.ClusterCredentialRepository
	clusterDataSourceRepo *gendata.ClusterDataSourceRepository
	clusterInfoRepo       *gendata.ClusterInfoRepository
	tx                    gendata.Transaction
	platform              *data.PlatformReferences
}

// NewClusterDataSourceCase 创建业务查询。
func NewClusterDataSourceCase(
	baseCase *biz.BaseCase,
	clusterCredentialRepo *gendata.ClusterCredentialRepository,
	clusterDataSourceRepo *gendata.ClusterDataSourceRepository,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	tx gendata.Transaction,
	platform *data.PlatformReferences,
) *ClusterDataSourceCase {
	return &ClusterDataSourceCase{
		BaseCase:              baseCase,
		clusterCredentialRepo: clusterCredentialRepo,
		clusterDataSourceRepo: clusterDataSourceRepo,
		clusterInfoRepo:       clusterInfoRepo,
		tx:                    tx,
		platform:              platform,
	}
}

// PageClusterDataSource 分页查询授权记录。
func (s *ClusterDataSourceCase) PageClusterDataSource(ctx context.Context, req *adminv1.PageClusterDataSourceRequest) (*adminv1.PageClusterDataSourceResponse, error) {
	rows, total, err := pageRows[adminv1.ClusterDataSource](ctx, s.BaseCase, new(s.clusterDataSourceRepo.Query(ctx).ClusterDataSource.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, clusterdatasourceRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Keyword: req.Keyword, Status: req.Status, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageClusterDataSourceResponse{ClusterDataSources: rows, Total: total}, nil
}

// GetClusterDataSource 查询指定授权记录。
func (s *ClusterDataSourceCase) GetClusterDataSource(ctx context.Context, req *adminv1.GetClusterDataSourceRequest) (*adminv1.ClusterDataSource, error) {
	return getRow[adminv1.ClusterDataSource](ctx, s.BaseCase, new(s.clusterDataSourceRepo.Query(ctx).ClusterDataSource.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, clusterdatasourceRead, req.GetId())
}

// SaveClusterDataSource 新增或更新所属集群的监控、成本数据源配置。
func (s *ClusterDataSourceCase) SaveClusterDataSource(ctx context.Context, req *adminv1.SaveClusterDataSourceRequest) (*adminv1.ClusterDataSource, error) {
	cluster, err := getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), nil, clusterinfoRead, req.ClusterId)
	if err != nil {
		return nil, err
	}
	var identity *authdata.UserTokenPayload
	var tenantID, projectID int64
	identity, tenantID, projectID, err = authorizeProject(ctx, s.BaseCase, s.platform, cluster.TenantId, cluster.ProjectId)
	if err != nil {
		return nil, err
	}
	if req.Name == "" || len([]rune(req.Name)) > 100 || len(req.Endpoint) > 512 || req.SourceType < 1 || req.SourceType > 2 || req.Status < 1 || req.Status > 2 {
		return nil, errorsx.InvalidArgument("数据源配置无效")
	}
	var endpoint *url.URL
	endpoint, err = url.Parse(req.Endpoint)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || (req.CredentialId != "" && endpoint.Scheme != "https") {
		return nil, errorsx.InvalidArgument("数据源地址无效，认证数据源必须使用 HTTPS")
	}
	if (req.ClusterScopeType == 1 && (req.ClusterLabel != "" || req.ClusterLabelValue != "")) || (req.ClusterScopeType == 2 && (!sourceLabel.MatchString(req.ClusterLabel) || req.ClusterLabelValue == "")) || req.ClusterScopeType < 1 || req.ClusterScopeType > 2 {
		return nil, errorsx.InvalidArgument("数据源集群范围配置无效")
	}
	if req.SourceType == 2 && req.ClusterScopeType == 2 && req.ClusterLabel != "cluster" {
		return nil, errorsx.InvalidArgument("OpenCost 共享数据源集群标签必须为 cluster")
	}
	var config any
	config, err = optionalJSON(req.Config)
	if err != nil {
		return nil, err
	}
	id := req.Id
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		var credentialID any
		if req.CredentialId != "" {
			var row *models.ClusterCredential
			row, err = loadCredential(ctx, s.clusterCredentialRepo, tenantID, projectID, req.CredentialId, 2)
			if err != nil {
				return err
			}
			credentialID = row.ID
		}
		id, err = saveConfig(new(s.clusterDataSourceRepo.Query(ctx).ClusterDataSource.WithContext(ctx).DO).Unscoped(), id, map[string]any{"tenant_id": tenantID, "cluster_id": req.ClusterId}, map[string]any{"name": req.Name, "source_type": req.SourceType, "endpoint": req.Endpoint, "credential_id": credentialID, "cluster_scope_type": req.ClusterScopeType, "cluster_label": req.ClusterLabel, "cluster_label_value": req.ClusterLabelValue, "config": config, "connection_status": 1, "last_checked_at": nil, "error_message": "", "status": req.Status}, identity.UserId)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetClusterDataSource(ctx, &adminv1.GetClusterDataSourceRequest{Id: id})
}

// DeleteClusterDataSource 删除已授权的数据源配置。
func (s *ClusterDataSourceCase) DeleteClusterDataSource(ctx context.Context, req *adminv1.DeleteClusterDataSourceRequest) (*emptypb.Empty, error) {
	row, err := s.GetClusterDataSource(ctx, &adminv1.GetClusterDataSourceRequest{Id: req.Id})
	if err != nil {
		return nil, err
	}
	var cluster *adminv1.ClusterInfo
	cluster, err = getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), nil, clusterinfoRead, row.ClusterId)
	if err != nil {
		return nil, err
	}
	var identity *authdata.UserTokenPayload
	var tenantID int64
	identity, tenantID, _, err = authorizeProject(ctx, s.BaseCase, s.platform, cluster.TenantId, cluster.ProjectId)
	if err != nil {
		return nil, err
	}
	err = deleteConfig(new(s.clusterDataSourceRepo.Query(ctx).ClusterDataSource.WithContext(ctx).DO).Unscoped(), req.Id, map[string]any{"tenant_id": tenantID, "cluster_id": row.ClusterId}, identity.UserId)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

var sourceLabel = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var clusterdatasourceRead = readSpec{
	table:      models.TableNameClusterDataSource,
	project:    false,
	softDelete: true,
	filters:    []string{"tenant_id", "cluster_id", "status"},
	search:     []string{"name"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  r.name,
  r.source_type,
  r.endpoint,
  COALESCE(CAST(r.credential_id AS CHAR),'') AS credential_id,
  r.cluster_scope_type,
  r.cluster_label,
  r.cluster_label_value,
  COALESCE(CAST(r.config AS CHAR),'') AS config,
  r.connection_status,
  COALESCE(CAST(r.last_checked_at AS CHAR),'') AS last_checked_at,
  r.error_message,
  r.status,
  COALESCE(CAST(r.created_by AS CHAR),'') AS created_by,
  COALESCE(CAST(r.updated_by AS CHAR),'') AS updated_by,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at,
  COALESCE(CAST(r.deleted_at AS CHAR),'') AS deleted_at`,
}

type costSource struct {
	datasource.Source
	SourceID int64
	Name     string
	Enabled  bool
}

// QueryClusterCost 查询项目范围内的 OpenCost 分配数据及实际连接状态。
func (s *ClusterDataSourceCase) QueryClusterCost(ctx context.Context, req *adminv1.QueryClusterCostRequest) (*adminv1.QueryClusterCostResponse, error) {
	start, err := time.Parse(time.RFC3339, req.StartTime)
	if err != nil {
		return nil, errorsx.InvalidArgument("成本查询开始时间无效")
	}
	var end time.Time
	end, err = time.Parse(time.RFC3339, req.EndTime)
	if err != nil || !end.After(start) || end.Sub(start) > 32*24*time.Hour || end.After(time.Now().Add(time.Minute)) {
		return nil, errorsx.InvalidArgument("成本查询时间范围无效")
	}
	query := new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped().As("c").Select(field.NewUnsafeFieldRaw(`c.id AS cluster_id, c.tenant_id, c.project_id, c.name AS cluster_name, COALESCE(d.id,0) AS source_id, COALESCE(d.name,'') AS name, COALESCE(d.credential_id,0) AS credential_id, COALESCE(d.endpoint,'') AS endpoint, COALESCE(d.cluster_label,'') AS cluster_label, COALESCE(d.cluster_label_value,'') AS cluster_label_value, COALESCE(d.cluster_scope_type,0) AS cluster_scope_type, COALESCE(d.status=1 AND c.status=1,0) AS enabled`)).LeftJoin(s.clusterDataSourceRepo.Query(ctx).ClusterDataSource.As("d"), field.NewUnsafeFieldRaw("c.id=d.cluster_id AND c.tenant_id=d.tenant_id AND d.source_type=2 AND d.deleted_at=0")).Where(field.NewUnsafeFieldRaw("c.deleted_at=0"))
	query, err = projectscope.Query(ctx, s.BaseCase, query, "c")
	if err != nil {
		return nil, err
	}
	if req.ClusterId != "" {
		query = query.Where(field.NewUnsafeFieldRaw("c.id=?", req.ClusterId))
	}
	var sources []costSource
	err = query.Order(field.NewUnsafeFieldRaw("c.sort,c.id")).Scan(&sources)
	if err != nil {
		return nil, err
	}
	response := &adminv1.QueryClusterCostResponse{}
	for _, source := range sources {
		id := strconv.FormatInt(source.ClusterID, 10)
		state := &adminv1.ClusterCostSource{ClusterId: id, ClusterName: source.ClusterName, Name: source.Name, Configured: source.SourceID > 0, Enabled: source.Enabled, ConnectionStatus: commonv1.ConnectionStatus_CONNECTION_STATUS_UNKNOWN}
		response.Sources = append(response.Sources, state)
		if !source.Enabled {
			continue
		}
		var rows []cost.Row
		rows, err = s.queryCost(ctx, source, start, end, req.Namespace)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			state.ConnectionStatus = commonv1.ConnectionStatus_CONNECTION_STATUS_OFFLINE
			continue
		}
		state.ConnectionStatus = commonv1.ConnectionStatus_CONNECTION_STATUS_ONLINE
		for _, row := range rows {
			response.Items = append(response.Items, &adminv1.ClusterCostRow{ClusterId: id, ClusterName: source.ClusterName, Namespace: row.Namespace, Cpu: row.CPU, Memory: row.RAM, Storage: row.Storage, Total: row.Total})
		}
	}
	return response, nil
}

// queryCost 使用配置的数据源和集群范围查询成本。
func (s *ClusterDataSourceCase) queryCost(ctx context.Context, source costSource, start, end time.Time, namespace string) ([]cost.Row, error) {
	config, err := source.Open(ctx, s.clusterCredentialRepo)
	if err != nil {
		return nil, err
	}
	var items []cost.Allocation
	items, err = (cost.Client{Endpoint: config.Endpoint, HTTP: config.HTTP}).Query(ctx, start, end)
	if err != nil {
		return nil, err
	}
	return datasource.NamespaceCosts(source.Source, items, namespace)
}
