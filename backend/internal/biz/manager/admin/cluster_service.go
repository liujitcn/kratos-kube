package admin

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm/clause"
)

// ClusterServiceCase 提供应用定义及版本管理业务。
type ClusterServiceCase struct {
	*biz.BaseCase
	services    *gendata.ClusterServiceRepository
	versions    *gendata.ClusterServiceVersionRepository
	configs     *gendata.ClusterServiceConfigRepository
	deployments *gendata.ClusterServiceDeploymentRepository
	clusters    *gendata.ClusterInfoRepository
	tx          gendata.Transaction
	platform    *data.PlatformReferences
}

// NewClusterServiceCase 创建应用管理业务。
func NewClusterServiceCase(baseCase *biz.BaseCase, services *gendata.ClusterServiceRepository, versions *gendata.ClusterServiceVersionRepository, configs *gendata.ClusterServiceConfigRepository, deployments *gendata.ClusterServiceDeploymentRepository, clusters *gendata.ClusterInfoRepository, tx gendata.Transaction, platform *data.PlatformReferences) *ClusterServiceCase {
	return &ClusterServiceCase{BaseCase: baseCase, services: services, versions: versions, configs: configs, deployments: deployments, clusters: clusters, tx: tx, platform: platform}
}

var clusterServiceRead = readSpec{table: models.TableNameClusterService, project: true, softDelete: true, filters: []string{"tenant_id", "project_id"}, search: []string{"code", "name"}, projection: "CAST(r.id AS CHAR) AS id, CAST(r.tenant_id AS CHAR) AS tenant_id, CAST(r.project_id AS CHAR) AS project_id, r.code, r.name, r.remark, r.source, r.status, CAST(r.created_by AS CHAR) AS created_by, CAST(r.updated_by AS CHAR) AS updated_by, CAST(r.created_at AS CHAR) AS created_at, CAST(r.updated_at AS CHAR) AS updated_at"}

// PageClusterService 分页查询授权项目中的平台应用。
func (s *ClusterServiceCase) PageClusterService(ctx context.Context, req *adminv1.PageClusterServiceRequest) (*adminv1.PageClusterServiceResponse, error) {
	query := s.services.Query(ctx).ClusterService
	rows, total, err := pageRows[adminv1.ClusterService](ctx, s.BaseCase, new(query.WithContext(ctx).DO).Unscoped(), s.clusters, clusterServiceRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, Keyword: req.Keyword, PageNum: int64(req.PageNum), PageSize: int64(req.PageSize)})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var detail *adminv1.ClusterServiceDetail
		detail, err = s.GetClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: row.Id})
		if err != nil {
			return nil, err
		}
		row.LatestVersion = detail.Application.LatestVersion
		row.DeploymentCount = detail.Application.DeploymentCount
	}
	return &adminv1.PageClusterServiceResponse{Applications: rows, Total: total}, nil
}

// GetClusterService 查询应用及其可访问的部署实例。
func (s *ClusterServiceCase) GetClusterService(ctx context.Context, req *adminv1.GetClusterServiceRequest) (*adminv1.ClusterServiceDetail, error) {
	query := s.services.Query(ctx).ClusterService
	application, err := getRow[adminv1.ClusterService](ctx, s.BaseCase, new(query.WithContext(ctx).DO).Unscoped(), s.clusters, clusterServiceRead, req.Id)
	if err != nil {
		return nil, err
	}
	id := parseApplicationID(application.Id)
	versionQuery := s.versions.Query(ctx).ClusterServiceVersion
	var versions []*models.ClusterServiceVersion
	versions, err = versionQuery.WithContext(ctx).Where(versionQuery.ClusterServiceID.Eq(id)).Order(versionQuery.ID.Desc()).Find()
	if err != nil {
		return nil, err
	}
	result := &adminv1.ClusterServiceDetail{Application: application}
	for _, version := range versions {
		result.Versions = append(result.Versions, applicationVersionView(version))
		if version.Status == 2 && application.LatestVersion == "" {
			application.LatestVersion = version.Version
		}
	}
	deploymentQuery := s.deployments.Query(ctx).ClusterServiceDeployment
	var deployments []*models.ClusterServiceDeployment
	deployments, err = deploymentQuery.WithContext(ctx).Where(deploymentQuery.ClusterServiceID.Eq(id)).Order(deploymentQuery.ID.Desc()).Find()
	if err != nil {
		return nil, err
	}
	for _, deployment := range deployments {
		var target *adminv1.ClusterInfo
		target, err = getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusters.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), s.clusters, clusterinfoRead, strconv.FormatInt(deployment.ClusterID, 10))
		if err != nil {
			continue
		}
		if target.TenantId != application.TenantId {
			continue
		}
		view := &adminv1.ClusterServiceDeployment{Id: strconv.FormatInt(deployment.ID, 10), ClusterServiceId: application.Id, ClusterId: strconv.FormatInt(deployment.ClusterID, 10), Namespace: deployment.Namespace, DesiredVersionId: applicationOptionalID(deployment.DesiredVersionID), CurrentVersionId: applicationOptionalID(deployment.CurrentVersionID), OperationId: applicationOptionalID(deployment.OperationID), Status: deployment.Status, CreatedAt: deployment.CreatedAt.Format(time.RFC3339Nano), UpdatedAt: deployment.UpdatedAt.Format(time.RFC3339Nano)}
		if applicationExternal(application.Source) {
			var ref applicationExternalRef
			if err = json.Unmarshal([]byte(deployment.ManagedResources), &ref); err != nil {
				return nil, errorsx.Internal("外部应用来源记录异常")
			}
			view.SourceResourceId = ref.ResourceID
		}
		result.Deployments = append(result.Deployments, view)
		if deployment.Status != 6 {
			application.DeploymentCount++
		}
	}
	return result, nil
}

// SaveClusterService 保存应用定义，首次导入可原子创建初始版本。
func (s *ClusterServiceCase) SaveClusterService(ctx context.Context, req *adminv1.SaveClusterServiceRequest) (*adminv1.ClusterService, error) {
	identity, tenant, project, err := authorizeProject(ctx, s.BaseCase, s.platform, req.TenantId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	if req.Code == "" || len(req.Code) > 64 || req.Name == "" || len(req.Name) > 100 || (req.Status != 1 && req.Status != 2) {
		return nil, errorsx.InvalidArgument("应用名称、编码或状态无效")
	}
	if (req.InitialVersion == "") != (req.ManifestContentSecret == "") || (req.Id != "" && req.InitialVersion != "") {
		return nil, errorsx.InvalidArgument("仅创建应用时可同时导入初始版本")
	}
	id := req.Id
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		query := s.services.Query(ctx).ClusterService
		row := &models.ClusterService{TenantID: tenant, ProjectID: project, Code: req.Code, Name: req.Name, Remark: req.Remark, Source: "manual", Status: req.Status, CreatedBy: identity.UserId, UpdatedBy: identity.UserId}
		if id == "" {
			if req.InitialVersion != "" {
				row.Source = "manifest"
			}
			if err = query.WithContext(ctx).Create(row); err != nil {
				return err
			}
			id = strconv.FormatInt(row.ID, 10)
		} else {
			row, _, err = s.lockApplication(ctx, id)
			if err != nil {
				return err
			}
			if row.TenantID != tenant || row.ProjectID != project {
				return errorsx.InvalidArgument("应用归属不可变更")
			}
			_, err = query.WithContext(ctx).Where(query.ID.Eq(row.ID)).Updates(map[string]any{"code": req.Code, "name": req.Name, "remark": req.Remark, "status": req.Status, "updated_by": identity.UserId, "updated_at": time.Now()})
			if err != nil {
				return err
			}
		}
		if req.InitialVersion != "" {
			_, err = s.saveDraft(ctx, row, identity.UserId, &adminv1.SaveClusterServiceVersionRequest{ClusterServiceId: id, Version: req.InitialVersion, ManifestContentSecret: req.ManifestContentSecret, ReplaceResources: true})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	var detail *adminv1.ClusterServiceDetail
	detail, err = s.GetClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: id})
	if err != nil {
		return nil, err
	}
	return detail.Application, nil
}

// DeleteClusterService 删除没有活动部署实例的应用。
func (s *ClusterServiceCase) DeleteClusterService(ctx context.Context, req *adminv1.GetClusterServiceRequest) (*emptypb.Empty, error) {
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		row, identity, err := s.lockApplication(ctx, req.Id)
		if err != nil {
			return err
		}
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		var count int64
		count, err = q.WithContext(ctx).Where(q.ClusterServiceID.Eq(row.ID), q.Status.Neq(6)).Count()
		if err != nil {
			return err
		}
		if count > 0 {
			if !applicationExternal(row.Source) {
				return errorsx.InvalidArgument("请先卸载应用部署实例")
			}
			_, err = q.WithContext(ctx).Where(q.ClusterServiceID.Eq(row.ID)).Updates(map[string]any{"status": 6, "updated_by": identity.UserId, "updated_at": time.Now()})
			if err != nil {
				return err
			}
		}
		query := s.services.Query(ctx).ClusterService
		_, err = query.WithContext(ctx).Where(query.ID.Eq(row.ID)).Updates(map[string]any{"deleted_at": time.Now().UnixMilli(), "updated_by": identity.UserId, "updated_at": time.Now()})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

// lockApplication 锁定应用并验证所属项目权限，串行化版本修改和发布操作。
func (s *ClusterServiceCase) lockApplication(ctx context.Context, id string) (*models.ClusterService, *authdata.UserTokenPayload, error) {
	parsed, err := positiveID(id)
	if err != nil {
		return nil, nil, err
	}
	q := s.services.Query(ctx).ClusterService
	var row *models.ClusterService
	row, err = q.WithContext(ctx).Where(q.ID.Eq(parsed)).Clauses(clause.Locking{Strength: "UPDATE"}).Take()
	if err != nil {
		return nil, nil, errorsx.ResourceNotFound("应用不存在或无访问权限")
	}
	var identity *authdata.UserTokenPayload
	identity, _, _, err = authorizeProject(ctx, s.BaseCase, s.platform, strconv.FormatInt(row.TenantID, 10), strconv.FormatInt(row.ProjectID, 10))
	if err != nil {
		return nil, nil, err
	}
	return row, identity, nil
}

// parseApplicationID 转换已通过校验或来自数据库的应用记录标识。
func parseApplicationID(id string) int64 { n, _ := strconv.ParseInt(id, 10, 64); return n }

// applicationOptionalID 将未关联的记录标识表示为空字符串。
func applicationOptionalID(id int64) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}
