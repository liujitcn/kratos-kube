package admin

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-core/server/requestmeta"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/liujitcn/kratos-kit/secretcrypto"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/i18n"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gen"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/validation"
	kubeyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"
)

// ClusterServiceCase 管理应用定义、版本、发现接入与发布记录。
type ClusterServiceCase struct {
	*biz.BaseCase
	services    *gendata.ClusterServiceRepository
	versions    *gendata.ClusterServiceVersionRepository
	configs     *gendata.ClusterServiceConfigRepository
	deployments *gendata.ClusterServiceDeploymentRepository
	clusters    *gendata.ClusterInfoRepository
	tx          gendata.Transaction
	platform    *data.PlatformReferences
	operations  *gendata.OperationRecordRepository
	monitor     *task.MonitorTask
	resources   *ResourceInfoCase
}

// NewClusterServiceCase 创建应用管理业务。
func NewClusterServiceCase(
	baseCase *biz.BaseCase,
	services *gendata.ClusterServiceRepository,
	versions *gendata.ClusterServiceVersionRepository,
	configs *gendata.ClusterServiceConfigRepository,
	deployments *gendata.ClusterServiceDeploymentRepository,
	clusters *gendata.ClusterInfoRepository,
	tx gendata.Transaction,
	platform *data.PlatformReferences,
	operations *gendata.OperationRecordRepository,
	monitor *task.MonitorTask,
	resources *ResourceInfoCase,
) *ClusterServiceCase {
	return &ClusterServiceCase{
		BaseCase:    baseCase,
		services:    services,
		versions:    versions,
		configs:     configs,
		deployments: deployments,
		clusters:    clusters,
		tx:          tx,
		platform:    platform,
		operations:  operations,
		monitor:     monitor,
		resources:   resources,
	}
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

// PreviewClusterServiceManifest 将清单拆分为独立资源并隐藏敏感资源内容。
func (s *ClusterServiceCase) PreviewClusterServiceManifest(ctx context.Context, req *adminv1.PreviewClusterServiceManifestRequest) (*adminv1.ClusterServiceResources, error) {
	objects, err := task.ParseApplicationManifest(req.ManifestContentSecret)
	if err != nil {
		return nil, errorsx.InvalidArgument(err.Error())
	}
	result := &adminv1.ClusterServiceResources{}
	for i, obj := range objects {
		var row *adminv1.ClusterServiceResource
		row, err = applicationResourceView(obj, int32(i))
		if err != nil {
			return nil, err
		}
		result.Resources = append(result.Resources, row)
	}
	return result, nil
}

// SaveClusterServiceVersion 保存应用的草稿版本并维护完整资源快照。
func (s *ClusterServiceCase) SaveClusterServiceVersion(ctx context.Context, req *adminv1.SaveClusterServiceVersionRequest) (*adminv1.ClusterServiceVersion, error) {
	var result *adminv1.ClusterServiceVersion
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		row, identity, err := s.lockApplication(ctx, req.ClusterServiceId)
		if err != nil {
			return err
		}
		if applicationExternal(row.Source) {
			return errorsx.InvalidArgument("外部应用版本由实际交付来源同步")
		}
		result, err = s.saveDraft(ctx, row, identity.UserId, req)
		return err
	})
	return result, err
}

// saveDraft 在应用行锁保护下创建或编辑草稿，可复制已保存的资源及保留未修改配置。
func (s *ClusterServiceCase) saveDraft(ctx context.Context, app *models.ClusterService, user int64, req *adminv1.SaveClusterServiceVersionRequest) (*adminv1.ClusterServiceVersion, error) {
	if req.Version == "" || len(req.Version) > 64 || len(req.Remark) > 500 {
		return nil, errorsx.InvalidArgument("应用版本或说明无效")
	}
	if req.Id != "" && req.BaseVersionId != "" {
		return nil, errorsx.InvalidArgument("编辑已有版本不能重新选择基础版本")
	}
	q := s.versions.Query(ctx).ClusterServiceVersion
	version := &models.ClusterServiceVersion{ClusterServiceID: app.ID, Version: req.Version, Remark: req.Remark, Status: 1, CreatedBy: user, UpdatedBy: user}
	var err error
	var baseID int64
	if req.Id != "" {
		version, err = q.WithContext(ctx).Where(q.ID.Eq(parseApplicationID(req.Id)), q.ClusterServiceID.Eq(app.ID)).Take()
		if err != nil {
			return nil, errorsx.ResourceNotFound("应用草稿不存在")
		}
		if version.Status != 1 || version.Digest != req.ExpectedDigest {
			return nil, errorsx.InvalidArgument("版本已发布或草稿已经变更，请刷新")
		}
		baseID = version.ID
	} else if req.BaseVersionId != "" {
		var base *models.ClusterServiceVersion
		base, err = q.WithContext(ctx).Where(q.ID.Eq(parseApplicationID(req.BaseVersionId)), q.ClusterServiceID.Eq(app.ID)).Take()
		if err != nil {
			return nil, errorsx.ResourceNotFound("基础版本不存在")
		}
		baseID = base.ID
	}
	var objects []*unstructured.Unstructured
	if baseID != 0 {
		var base []applicationResourceSnapshot
		base, err = s.loadApplicationResources(ctx, baseID)
		if err != nil {
			return nil, err
		}
		if !req.ReplaceResources {
			for _, item := range base {
				objects = append(objects, item.object)
			}
		} else {
			retained := make(map[string]bool, len(req.RetainedResourceHashes))
			for _, hash := range req.RetainedResourceHashes {
				if retained[hash] {
					return nil, errorsx.InvalidArgument("资源保留标识重复")
				}
				retained[hash] = true
			}
			for _, item := range base {
				if retained[item.row.IdentityHash] {
					objects = append(objects, item.object)
					delete(retained, item.row.IdentityHash)
				}
			}
			if len(retained) > 0 {
				return nil, errorsx.InvalidArgument("待保留资源已不存在")
			}
		}
	} else if len(req.RetainedResourceHashes) > 0 {
		return nil, errorsx.InvalidArgument("没有可保留的基础版本")
	}
	if req.ManifestContentSecret != "" {
		if !req.ReplaceResources {
			return nil, errorsx.InvalidArgument("更新清单时必须明确替换资源")
		}
		var parsed []*unstructured.Unstructured
		parsed, err = task.ParseApplicationManifest(req.ManifestContentSecret)
		if err != nil {
			return nil, errorsx.InvalidArgument(err.Error())
		}
		objects = append(objects, parsed...)
	}
	version.Version, version.Remark, version.UpdatedBy = req.Version, req.Remark, user
	return s.saveApplicationResourceVersion(ctx, version, objects)
}

// saveApplicationResourceVersion 保存版本资源快照，平台与外部来源共享加密和身份校验逻辑。
func (s *ClusterServiceCase) saveApplicationResourceVersion(ctx context.Context, version *models.ClusterServiceVersion, objects []*unstructured.Unstructured) (*adminv1.ClusterServiceVersion, error) {
	if len(objects) > 200 {
		return nil, errorsx.InvalidArgument("应用资源数量超过限制")
	}
	key, err := applicationManifestKey(ctx)
	if err != nil {
		return nil, err
	}
	// 摘要使用有密钥的计算方式，避免低熵敏感配置被通过摘要推测。
	digest := hmac.New(sha256.New, key)
	seen := make(map[string]bool, len(objects))
	snapshots := make([]applicationResourceSnapshot, 0, len(objects))
	for _, obj := range objects {
		hash := applicationResourceIdentity(obj)
		if seen[hash] {
			return nil, errorsx.InvalidArgument("应用清单包含重复资源")
		}
		seen[hash] = true
		var raw []byte
		raw, err = json.Marshal(obj.Object)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, applicationResourceSnapshot{row: &models.ClusterServiceConfig{APIVersion: obj.GetAPIVersion(), APIGroup: obj.GroupVersionKind().Group, Kind: obj.GetKind(), Name: obj.GetName(), IdentityHash: hash, Sort: int32(len(snapshots))}, object: obj, raw: raw})
		digest.Write(raw)
		digest.Write([]byte{0})
	}
	version.Digest = fmt.Sprintf("%x", digest.Sum(nil))
	q := s.versions.Query(ctx).ClusterServiceVersion
	version.UpdatedAt = time.Now()
	if version.ID == 0 {
		err = q.WithContext(ctx).Create(version)
	} else {
		_, err = q.WithContext(ctx).Where(q.ID.Eq(version.ID)).Updates(map[string]any{"version": version.Version, "remark": version.Remark, "digest": version.Digest, "updated_by": version.UpdatedBy, "updated_at": version.UpdatedAt})
	}
	if err != nil {
		return nil, err
	}
	configQuery := s.configs.Query(ctx).ClusterServiceConfig
	_, err = configQuery.WithContext(ctx).Where(configQuery.ClusterServiceVersionID.Eq(version.ID)).Delete()
	if err != nil {
		return nil, err
	}
	for _, snapshot := range snapshots {
		row := snapshot.row
		row.ClusterServiceVersionID = version.ID
		row.Manifest, err = secretcrypto.EncryptFieldEnvelope(key, applicationManifestAAD(version.ID, row.IdentityHash), string(snapshot.raw))
		if err != nil {
			return nil, err
		}
		if err = configQuery.WithContext(ctx).Create(row); err != nil {
			return nil, err
		}
	}
	return applicationVersionView(version), nil
}

// GetClusterServiceVersion 查询已授权的版本及独立资源配置。
func (s *ClusterServiceCase) GetClusterServiceVersion(ctx context.Context, req *adminv1.GetClusterServiceVersionRequest) (*adminv1.ClusterServiceVersionDetail, error) {
	version, err := s.readApplicationVersion(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	var resources []applicationResourceSnapshot
	resources, err = s.loadApplicationResources(ctx, version.ID)
	if err != nil {
		return nil, err
	}
	result := &adminv1.ClusterServiceVersionDetail{Version: applicationVersionView(version)}
	for _, resource := range resources {
		var view *adminv1.ClusterServiceResource
		view, err = applicationResourceView(resource.object, resource.row.Sort)
		if err != nil {
			return nil, err
		}
		view.Id = strconv.FormatInt(resource.row.ID, 10)
		view.ClusterServiceVersionId = req.Id
		result.Resources = append(result.Resources, view)
	}
	return result, nil
}

// PublishClusterServiceVersion 发布并冻结已确认的非空草稿版本。
func (s *ClusterServiceCase) PublishClusterServiceVersion(ctx context.Context, req *adminv1.GetClusterServiceVersionRequest) (*adminv1.ClusterServiceVersion, error) {
	version, err := s.readApplicationVersion(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		app, identity, err := s.lockApplication(ctx, strconv.FormatInt(version.ClusterServiceID, 10))
		if err != nil {
			return err
		}
		if applicationExternal(app.Source) {
			return errorsx.InvalidArgument("外部应用版本由实际交付来源同步")
		}
		q := s.versions.Query(ctx).ClusterServiceVersion
		version, err = q.WithContext(ctx).Where(q.ID.Eq(version.ID), q.ClusterServiceID.Eq(version.ClusterServiceID)).Take()
		if err != nil {
			return err
		}
		if version.Digest != req.ExpectedDigest || version.Status != 1 {
			return errorsx.InvalidArgument("版本已经发布或草稿发生变更")
		}
		configQuery := s.configs.Query(ctx).ClusterServiceConfig
		var count int64
		count, err = configQuery.WithContext(ctx).Where(configQuery.ClusterServiceVersionID.Eq(version.ID)).Count()
		if err != nil {
			return err
		}
		if count == 0 {
			return errorsx.InvalidArgument("空版本不能发布")
		}
		now := time.Now()
		_, err = q.WithContext(ctx).Where(q.ID.Eq(version.ID), q.Status.Eq(1)).Updates(map[string]any{"status": 2, "published_at": now, "updated_at": now, "updated_by": identity.UserId})
		if err != nil {
			return err
		}
		version.Status, version.PublishedAt, version.UpdatedAt, version.UpdatedBy = 2, &now, now, identity.UserId
		return nil
	})
	if err != nil {
		return nil, err
	}
	return applicationVersionView(version), nil
}

// CompareClusterServiceVersion 对比同一应用版本中的资源新增、修改与删除。
func (s *ClusterServiceCase) CompareClusterServiceVersion(ctx context.Context, req *adminv1.CompareClusterServiceVersionRequest) (*adminv1.CompareClusterServiceVersionResponse, error) {
	source, err := s.readApplicationVersion(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	var target *models.ClusterServiceVersion
	target, err = s.readApplicationVersion(ctx, req.TargetId)
	if err != nil {
		return nil, err
	}
	if source.ClusterServiceID != target.ClusterServiceID {
		return nil, errorsx.InvalidArgument("只能对比同一应用的版本")
	}
	var left, right []applicationResourceSnapshot
	left, err = s.loadApplicationResources(ctx, source.ID)
	if err != nil {
		return nil, err
	}
	right, err = s.loadApplicationResources(ctx, target.ID)
	if err != nil {
		return nil, err
	}
	old := make(map[string]applicationResourceSnapshot, len(left))
	for _, row := range left {
		old[row.row.IdentityHash] = row
	}
	result := &adminv1.CompareClusterServiceVersionResponse{}
	for _, row := range right {
		before, exists := old[row.row.IdentityHash]
		delete(old, row.row.IdentityHash)
		if exists && slices.Equal(before.raw, row.raw) {
			continue
		}
		diff := &adminv1.ClusterServiceResourceDifference{IdentityHash: row.row.IdentityHash, Change: "added"}
		diff.Target, err = applicationResourceView(row.object, row.row.Sort)
		if err != nil {
			return nil, err
		}
		if exists {
			diff.Change = "modified"
			diff.Source, err = applicationResourceView(before.object, before.row.Sort)
			if err != nil {
				return nil, err
			}
		}
		result.Differences = append(result.Differences, diff)
	}
	for _, row := range left {
		if _, exists := old[row.row.IdentityHash]; !exists {
			continue
		}
		var view *adminv1.ClusterServiceResource
		view, err = applicationResourceView(row.object, row.row.Sort)
		if err != nil {
			return nil, err
		}
		result.Differences = append(result.Differences, &adminv1.ClusterServiceResourceDifference{IdentityHash: row.row.IdentityHash, Change: "removed", Source: view})
	}
	return result, nil
}

// readApplicationVersion 读取版本并依据所属应用验证权限。
func (s *ClusterServiceCase) readApplicationVersion(ctx context.Context, id string) (*models.ClusterServiceVersion, error) {
	parsed, err := positiveID(id)
	if err != nil {
		return nil, err
	}
	q := s.versions.Query(ctx).ClusterServiceVersion
	var version *models.ClusterServiceVersion
	version, err = q.WithContext(ctx).Where(q.ID.Eq(parsed)).Take()
	if err != nil {
		return nil, errorsx.ResourceNotFound("应用版本不存在或无访问权限")
	}
	appQuery := s.services.Query(ctx).ClusterService
	_, err = getRow[adminv1.ClusterService](ctx, s.BaseCase, new(appQuery.WithContext(ctx).DO).Unscoped(), s.clusters, clusterServiceRead, strconv.FormatInt(version.ClusterServiceID, 10))
	if err != nil {
		return nil, err
	}
	return version, nil
}

// applicationResourceSnapshot 表示加密持久化前或解密后的资源快照。
type applicationResourceSnapshot struct {
	row    *models.ClusterServiceConfig
	object *unstructured.Unstructured
	raw    []byte
}

// loadApplicationResources 按版本读取并解密独立资源快照。
func (s *ClusterServiceCase) loadApplicationResources(ctx context.Context, versionID int64) ([]applicationResourceSnapshot, error) {
	q := s.configs.Query(ctx).ClusterServiceConfig
	rows, err := q.WithContext(ctx).Where(q.ClusterServiceVersionID.Eq(versionID)).Order(q.Sort, q.ID).Find()
	if err != nil {
		return nil, err
	}
	var key []byte
	key, err = applicationManifestKey(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]applicationResourceSnapshot, 0, len(rows))
	for _, row := range rows {
		var raw string
		raw, err = secretcrypto.DecryptFieldEnvelope(key, applicationManifestAAD(versionID, row.IdentityHash), row.Manifest)
		if err != nil {
			return nil, err
		}
		obj := &unstructured.Unstructured{}
		if err = obj.UnmarshalJSON([]byte(raw)); err != nil {
			return nil, err
		}
		if applicationResourceIdentity(obj) != row.IdentityHash {
			return nil, errorsx.Internal("资源快照身份校验失败")
		}
		result = append(result, applicationResourceSnapshot{row: row, object: obj, raw: []byte(raw)})
	}
	return result, nil
}

type applicationReleaseRequest struct {
	application *models.ClusterService
	deployment  *models.ClusterServiceDeployment
	versionID   int64
	userID      int64
	digest      string
	release     task.ApplicationRelease
}

// PreviewClusterServiceRelease 预检已授权的应用发布目标与资源差异。
func (s *ClusterServiceCase) PreviewClusterServiceRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*adminv1.ClusterServiceReleaseResult, error) {
	var prepared *applicationReleaseRequest
	var err error
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		prepared, err = s.prepareRelease(ctx, req)
		return err
	})
	if err != nil {
		return nil, err
	}
	outcome := s.monitor.RunApplicationRelease(ctx, prepared.release, true)
	return &adminv1.ClusterServiceReleaseResult{DeploymentId: applicationOptionalID(prepared.deployment.ID), Status: int32(outcome.Status), Message: i18n.Localize(ctx, outcome.Message), Items: applicationReleaseItems(ctx, outcome.Items), PlanDigest: prepared.digest, CurrentVersionId: applicationOptionalID(prepared.deployment.CurrentVersionID), DesiredVersionId: applicationOptionalID(prepared.versionID), PlanAction: req.Action}, nil
}

// RunClusterServiceRelease 持久化发布意图，执行资源变更并原子更新发布记录和部署版本。
func (s *ClusterServiceCase) RunClusterServiceRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*adminv1.ClusterServiceReleaseResult, error) {
	if !operationKeyPattern.MatchString(req.OperationKey) || req.ExpectedPlanDigest == "" {
		return nil, errorsx.InvalidArgument("缺少确认过的部署计划或操作标识")
	}
	var prepared *applicationReleaseRequest
	var record *models.OperationRecord
	var result *adminv1.ClusterServiceReleaseResult
	var err error
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		var app *models.ClusterService
		var identity *authdata.UserTokenPayload
		app, identity, err = s.lockApplication(ctx, req.ClusterServiceId)
		if err != nil {
			return err
		}
		var hash string
		hash, err = applicationRequestHash(req, identity.UserId)
		if err != nil {
			return err
		}
		operations := s.operations.Query(ctx).OperationRecord
		record, err = operations.WithContext(ctx).Where(operations.TenantID.Eq(app.TenantID), operations.OperationKey.Eq(req.OperationKey)).Take()
		if err == nil {
			if record.RequestHash != hash || record.ApplicationDeploymentID == 0 {
				return errorsx.InvalidArgument("操作标识已被使用")
			}
			var deployment *models.ClusterServiceDeployment
			deployment, err = s.authorizedDeployment(ctx, record.ApplicationDeploymentID)
			if err != nil {
				return err
			}
			if record.Status == 2 && deployment.OperationID == record.ID && deployment.Status == 2 && time.Since(deployment.UpdatedAt) >= 5*time.Minute {
				if err = s.expireApplicationRelease(ctx, deployment); err != nil {
					return err
				}
				record.Status, record.ErrorMessage = 6, "发布执行结果未确认"
			}
			result, err = applicationStoredRelease(ctx, record, deployment)
			if err == nil {
				result.PlanDigest = req.ExpectedPlanDigest
			}
			return err
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		prepared, err = s.prepareRelease(ctx, req)
		if err != nil {
			return err
		}
		if prepared.digest != req.ExpectedPlanDigest {
			return errorsx.InvalidArgument("部署计划已经变更，请重新预检")
		}
		deployment := prepared.deployment
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		now := time.Now().UTC()
		if deployment.ID == 0 {
			deployment.ManagedResources = "[]"
			deployment.CreatedBy = identity.UserId
			deployment.UpdatedBy = identity.UserId
			if err = q.WithContext(ctx).Create(deployment); err != nil {
				return err
			}
		}
		prepared.release.DeploymentID = strconv.FormatInt(deployment.ID, 10)
		inventory := applicationReleaseInventory(prepared.release)
		var encoded []byte
		encoded, err = json.Marshal(inventory)
		if err != nil {
			return err
		}
		record = &models.OperationRecord{TenantID: app.TenantID, ClusterID: deployment.ClusterID, OperationKey: req.OperationKey, RequestHash: hash, RequestID: requestmeta.RequestID(ctx), TraceID: requestmeta.TraceID(ctx), TargetType: 5, Kind: "Application", Namespace: deployment.Namespace, Name: app.Name, ApplicationDeploymentID: deployment.ID, ApplicationVersionID: prepared.versionID, Action: req.Action, ExpectedVersion: applicationOptionalID(deployment.CurrentVersionID), Status: 2, Params: "{}", Result: "[]", CreatedBy: identity.UserId, UpdatedBy: identity.UserId, StartedAt: &now}
		if err = operations.WithContext(ctx).Create(record); err != nil {
			return err
		}
		_, err = q.WithContext(ctx).Where(q.ID.Eq(deployment.ID)).Updates(map[string]any{"desired_version_id": prepared.versionID, "operation_id": record.ID, "managed_resources": string(encoded), "status": 2, "updated_by": identity.UserId, "updated_at": now})
		return err
	})
	if err != nil {
		return nil, err
	}
	if result != nil {
		return result, nil
	}
	execution, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	outcome := s.monitor.RunApplicationRelease(execution, prepared.release, false)
	return s.completeRelease(ctx, prepared, record, outcome)
}

// completeRelease 按操作记录结束发布，部分失败时保留以前已确认版本和历史资源清单。
func (s *ClusterServiceCase) completeRelease(ctx context.Context, prepared *applicationReleaseRequest, record *models.OperationRecord, outcome task.ApplicationReleaseOutcome) (*adminv1.ClusterServiceReleaseResult, error) {
	deployment := prepared.deployment
	currentVersion := deployment.CurrentVersionID
	status := int32(4)
	switch outcome.Status {
	case 3:
		currentVersion = prepared.versionID
		status = 3
		if prepared.versionID == 0 {
			status = 6
		}
	case 6:
		status = 5
	}
	result := &adminv1.ClusterServiceReleaseResult{DeploymentId: strconv.FormatInt(deployment.ID, 10), OperationId: strconv.FormatInt(record.ID, 10), Status: int32(outcome.Status), Message: i18n.Localize(ctx, outcome.Message), Items: applicationReleaseItems(ctx, outcome.Items), PlanDigest: prepared.digest, CurrentVersionId: applicationOptionalID(currentVersion), DesiredVersionId: applicationOptionalID(prepared.versionID), PlanAction: record.Action}
	encoded, err := json.Marshal(outcome.Items)
	if err != nil {
		return nil, err
	}
	finalCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = s.tx.Transaction(finalCtx, func(ctx context.Context) error {
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		values := map[string]any{"status": status, "current_version_id": currentVersion, "updated_at": time.Now().UTC()}
		if outcome.Status == 3 || outcome.Status == 4 {
			refs := prepared.release.Previous
			if outcome.Status == 3 {
				refs = applicationCurrentInventory(prepared.release)
			}
			if refs == nil {
				refs = []task.ApplicationResourceRef{}
			}
			var inventory []byte
			inventory, err = json.Marshal(refs)
			if err != nil {
				return err
			}
			values["managed_resources"] = string(inventory)
		}
		var updated gen.ResultInfo
		updated, err = q.WithContext(ctx).Where(q.ID.Eq(deployment.ID), q.OperationID.Eq(record.ID), q.Status.Eq(2)).Updates(values)
		if err != nil {
			return err
		}
		if updated.RowsAffected != 1 {
			return errorsx.Internal("部署实例已经变化，发布结果需要核对")
		}
		operations := s.operations.Query(ctx).OperationRecord
		errorMessage := ""
		if outcome.Status != 3 {
			errorMessage = outcome.Message
		}
		updated, err = operations.WithContext(ctx).Where(operations.ID.Eq(record.ID), operations.Status.Eq(2)).Updates(map[string]any{"status": outcome.Status, "result": string(encoded), "error_message": errorMessage, "completed_at": time.Now().UTC()})
		if err != nil {
			return err
		}
		if updated.RowsAffected != 1 {
			return errorsx.Internal("发布操作记录已经变化")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// prepareRelease 校验应用及目标集群权限，计算版本快照、历史资源和并发校验摘要。
func (s *ClusterServiceCase) prepareRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*applicationReleaseRequest, error) {
	app, identity, err := s.lockApplication(ctx, req.ClusterServiceId)
	if err != nil {
		return nil, err
	}
	if applicationExternal(app.Source) {
		return nil, errorsx.InvalidArgument("外部应用的发布由原交付来源管理")
	}
	if len(validation.IsDNS1123Label(req.Namespace)) > 0 {
		return nil, errorsx.InvalidArgument("命名空间无效")
	}
	var cluster *adminv1.ClusterInfo
	cluster, err = getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusters.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), s.clusters, clusterinfoRead, req.ClusterId)
	if err != nil {
		return nil, err
	}
	if cluster.TenantId != strconv.FormatInt(app.TenantID, 10) || cluster.Status != 1 {
		return nil, errorsx.InvalidArgument("目标集群不可用或不属于应用租户")
	}
	clusterID := parseApplicationID(cluster.Id)
	q := s.deployments.Query(ctx).ClusterServiceDeployment
	var deployment *models.ClusterServiceDeployment
	deployment, err = q.WithContext(ctx).Where(q.ClusterServiceID.Eq(app.ID), q.ClusterID.Eq(clusterID), q.Namespace.Eq(req.Namespace)).Take()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		deployment = &models.ClusterServiceDeployment{ClusterServiceID: app.ID, ClusterID: clusterID, Namespace: req.Namespace, Status: 1}
	} else if err != nil {
		return nil, err
	}
	if deployment.Status == 2 {
		if time.Since(deployment.UpdatedAt) < 5*time.Minute {
			return nil, errorsx.InvalidArgument("部署实例正在执行发布，请稍后查询结果")
		}
		if err = s.expireApplicationRelease(ctx, deployment); err != nil {
			return nil, err
		}
	}
	prepared := &applicationReleaseRequest{application: app, deployment: deployment, userID: identity.UserId, release: task.ApplicationRelease{ClusterID: clusterID, Namespace: req.Namespace, ApplicationID: req.ClusterServiceId, DeploymentID: strconv.FormatInt(deployment.ID, 10)}}
	if deployment.ManagedResources != "" {
		if err = json.Unmarshal([]byte(deployment.ManagedResources), &prepared.release.Previous); err != nil {
			return nil, errorsx.Internal("部署资源记录异常")
		}
	}
	versionDigest := ""
	switch req.Action {
	case "uninstall":
		if req.VersionId != "" || deployment.ID == 0 || deployment.Status == 6 {
			return nil, errorsx.InvalidArgument("没有可卸载的部署实例")
		}
	case "deploy", "upgrade", "rollback":
		if app.Status != 1 {
			return nil, errorsx.InvalidArgument("应用已停用")
		}
		if req.Action != "deploy" && deployment.CurrentVersionID == 0 {
			return nil, errorsx.InvalidArgument("部署实例尚未存在已确认版本")
		}
		if req.Action == "deploy" && deployment.CurrentVersionID != 0 {
			return nil, errorsx.InvalidArgument("应用已部署，请使用升级或回滚")
		}
		versionQuery := s.versions.Query(ctx).ClusterServiceVersion
		var version *models.ClusterServiceVersion
		version, err = versionQuery.WithContext(ctx).Where(versionQuery.ID.Eq(parseApplicationID(req.VersionId)), versionQuery.ClusterServiceID.Eq(app.ID), versionQuery.Status.Eq(2)).Take()
		if err != nil {
			return nil, errorsx.ResourceNotFound("已发布的应用版本不存在")
		}
		prepared.versionID = version.ID
		versionDigest = version.Digest
		prepared.release.Version = version.Version
		var resources []applicationResourceSnapshot
		resources, err = s.loadApplicationResources(ctx, version.ID)
		if err != nil {
			return nil, err
		}
		for _, resource := range resources {
			prepared.release.Objects = append(prepared.release.Objects, resource.object)
		}
		if len(prepared.release.Objects) == 0 {
			return nil, errorsx.InvalidArgument("应用版本没有资源配置")
		}
	default:
		return nil, errorsx.InvalidArgument("不支持的应用发布操作")
	}
	prepared.digest = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s:%d:%d:%d:%d:%s:%s:%s", app.ID, clusterID, req.Namespace, deployment.ID, deployment.OperationID, deployment.CurrentVersionID, prepared.versionID, req.Action, versionDigest, deployment.ManagedResources))))
	return prepared, nil
}

// expireApplicationRelease 在应用行锁保护下结束已超时的操作，保留已确认版本和资源清单。
func (s *ClusterServiceCase) expireApplicationRelease(ctx context.Context, deployment *models.ClusterServiceDeployment) error {
	now := time.Now().UTC()
	operations := s.operations.Query(ctx).OperationRecord
	_, err := operations.WithContext(ctx).Where(operations.ID.Eq(deployment.OperationID), operations.Status.Eq(2)).Updates(map[string]any{"status": 6, "error_message": "发布执行结果未确认", "completed_at": now})
	if err != nil {
		return err
	}
	q := s.deployments.Query(ctx).ClusterServiceDeployment
	_, err = q.WithContext(ctx).Where(q.ID.Eq(deployment.ID), q.OperationID.Eq(deployment.OperationID), q.Status.Eq(2)).Updates(map[string]any{"status": 5, "updated_at": now})
	if err == nil {
		deployment.Status, deployment.UpdatedAt = 5, now
	}
	return err
}

// ListClusterServiceReleases 分页查询目标部署实例的发布历史。
func (s *ClusterServiceCase) ListClusterServiceReleases(ctx context.Context, req *adminv1.ListClusterServiceReleasesRequest) (*adminv1.ListClusterServiceReleasesResponse, error) {
	id, err := positiveID(req.DeploymentId)
	if err != nil {
		return nil, err
	}
	if _, err = s.authorizedDeployment(ctx, id); err != nil {
		return nil, err
	}
	query := s.operations.Query(ctx).OperationRecord
	limit := int(req.PageSize)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	page := min(max(int(req.PageNum), 1), 100000)
	var records []*models.OperationRecord
	var total int64
	records, total, err = query.WithContext(ctx).Where(query.ApplicationDeploymentID.Eq(id)).Order(query.ID.Desc()).FindByPage((page-1)*limit, limit)
	if err != nil {
		return nil, err
	}
	result := &adminv1.ListClusterServiceReleasesResponse{Total: total}
	for _, row := range records {
		var items []task.ApplicationReleaseItem
		if row.Result != "" {
			if err = json.Unmarshal([]byte(row.Result), &items); err != nil {
				return nil, err
			}
		}
		view := &adminv1.ClusterServiceReleaseRecord{Id: strconv.FormatInt(row.ID, 10), ApplicationVersionId: applicationOptionalID(row.ApplicationVersionID), Action: row.Action, Status: row.Status, CreatedBy: strconv.FormatInt(row.CreatedBy, 10), CreatedAt: row.CreatedAt.Format(time.RFC3339Nano), ErrorMessage: i18n.Localize(ctx, row.ErrorMessage), Items: applicationReleaseItems(ctx, items)}
		if row.CompletedAt != nil {
			view.CompletedAt = row.CompletedAt.Format(time.RFC3339Nano)
		}
		result.Releases = append(result.Releases, view)
	}
	return result, nil
}

// authorizedDeployment 验证部署实例关联应用及目标集群两侧的访问权限。
func (s *ClusterServiceCase) authorizedDeployment(ctx context.Context, id int64) (*models.ClusterServiceDeployment, error) {
	q := s.deployments.Query(ctx).ClusterServiceDeployment
	deployment, err := q.WithContext(ctx).Where(q.ID.Eq(id)).Take()
	if err != nil {
		return nil, errorsx.ResourceNotFound("部署实例不存在")
	}
	appQuery := s.services.Query(ctx).ClusterService
	var app *adminv1.ClusterService
	app, err = getRow[adminv1.ClusterService](ctx, s.BaseCase, new(appQuery.WithContext(ctx).DO).Unscoped(), s.clusters, clusterServiceRead, strconv.FormatInt(deployment.ClusterServiceID, 10))
	if err != nil {
		return nil, err
	}
	var cluster *adminv1.ClusterInfo
	cluster, err = getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusters.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), s.clusters, clusterinfoRead, strconv.FormatInt(deployment.ClusterID, 10))
	if err != nil {
		return nil, err
	}
	if cluster.TenantId != app.TenantId {
		return nil, errorsx.PermissionDenied("部署实例不属于应用租户")
	}
	return deployment, nil
}

// applicationExternalRef 保存外部交付来源的稳定资源身份。
type applicationExternalRef struct {
	ResourceID string `json:"resource_id"`
	UID        string `json:"uid"`
}

// RegisterDiscoveredClusterService 将已授权的外部交付来源登记为应用，并保存当前观测版本。
func (s *ClusterServiceCase) RegisterDiscoveredClusterService(ctx context.Context, req *adminv1.RegisterDiscoveredClusterServiceRequest) (*adminv1.ClusterServiceDetail, error) {
	if req.Code == "" || len(req.Code) > 64 || req.Name == "" || len(req.Name) > 100 {
		return nil, errorsx.InvalidArgument("应用编码或名称无效")
	}
	row, err := s.resources.GetResourceInfo(ctx, &adminv1.GetResourceInfoRequest{Id: req.ResourceId})
	if err != nil {
		return nil, err
	}
	var cluster *adminv1.ClusterInfo
	cluster, err = getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusters.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), s.clusters, clusterinfoRead, row.ClusterId)
	if err != nil {
		return nil, err
	}
	var identity *authdata.UserTokenPayload
	var tenant, project int64
	identity, tenant, project, err = authorizeProject(ctx, s.BaseCase, s.platform, cluster.TenantId, cluster.ProjectId)
	if err != nil {
		return nil, err
	}
	if cluster.Status != 1 || row.Namespace == "" || row.RemovedAt != "" {
		return nil, errorsx.InvalidArgument("外部应用来源不可用")
	}
	var labels map[string]string
	if row.Labels != "" {
		if err = json.Unmarshal([]byte(row.Labels), &labels); err != nil {
			return nil, errorsx.Internal("资源标签记录异常")
		}
	}
	if labels["kratos-kube.io/deployment-id"] != "" {
		return nil, errorsx.InvalidArgument("资源已由平台应用管理")
	}
	var source, revision string
	var objects []*unstructured.Unstructured
	source, revision, objects, err = s.discoveredSnapshot(ctx, row)
	if err != nil {
		return nil, err
	}
	app := &models.ClusterService{TenantID: tenant, ProjectID: project, Code: req.Code, Name: req.Name, Source: source, Status: 1, CreatedBy: identity.UserId, UpdatedBy: identity.UserId}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		// 锁定来源行，避免并发重复登记。已删除的应用允许重新登记。
		resources := s.resources.resourceInfoRepo.Query(ctx).ResourceInfo
		if _, err = resources.WithContext(ctx).Where(resources.ID.Eq(parseApplicationID(row.Id))).Clauses(clause.Locking{Strength: "UPDATE"}).Take(); err != nil {
			return err
		}
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		var deployments []*models.ClusterServiceDeployment
		deployments, err = q.WithContext(ctx).Where(q.ClusterID.Eq(parseApplicationID(row.ClusterId)), q.Namespace.Eq(row.Namespace), q.Status.Neq(6)).Find()
		if err != nil {
			return err
		}
		for _, deployment := range deployments {
			var ref applicationExternalRef
			if json.Unmarshal([]byte(deployment.ManagedResources), &ref) == nil && ref.ResourceID == row.Id {
				return errorsx.InvalidArgument("来源已登记为平台应用")
			}
		}
		if err = s.services.Query(ctx).ClusterService.WithContext(ctx).Create(app); err != nil {
			return err
		}
		var ref []byte
		ref, err = json.Marshal(applicationExternalRef{ResourceID: row.Id, UID: row.Uid})
		if err != nil {
			return err
		}
		deployment := &models.ClusterServiceDeployment{ClusterServiceID: app.ID, ClusterID: parseApplicationID(row.ClusterId), Namespace: row.Namespace, ManagedResources: string(ref), Status: 3, CreatedBy: identity.UserId, UpdatedBy: identity.UserId}
		if err = q.WithContext(ctx).Create(deployment); err != nil {
			return err
		}
		return s.saveDiscoveredSnapshot(ctx, app, deployment, identity.UserId, revision, objects)
	})
	if err != nil {
		return nil, err
	}
	return s.GetClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: strconv.FormatInt(app.ID, 10)})
}

// SyncDiscoveredClusterService 将外部来源的当前实际版本同步为不可变快照。
func (s *ClusterServiceCase) SyncDiscoveredClusterService(ctx context.Context, req *adminv1.GetClusterServiceRequest) (*adminv1.ClusterServiceDetail, error) {
	detail, err := s.GetClusterService(ctx, req)
	if err != nil {
		return nil, err
	}
	if !applicationExternal(detail.Application.Source) || len(detail.Deployments) != 1 || detail.Deployments[0].SourceResourceId == "" {
		return nil, errorsx.InvalidArgument("应用没有可同步的外部交付来源")
	}
	view := detail.Deployments[0]
	var row *adminv1.ResourceInfo
	row, err = s.resources.GetResourceInfo(ctx, &adminv1.GetResourceInfoRequest{Id: view.SourceResourceId})
	if err != nil {
		return nil, err
	}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		app, identity, err := s.lockApplication(ctx, req.Id)
		if err != nil {
			return err
		}
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		var deployment *models.ClusterServiceDeployment
		deployment, err = q.WithContext(ctx).Where(q.ID.Eq(parseApplicationID(view.Id)), q.ClusterServiceID.Eq(app.ID), q.Status.Eq(3)).Take()
		if err != nil {
			return err
		}
		var ref applicationExternalRef
		if err = json.Unmarshal([]byte(deployment.ManagedResources), &ref); err != nil || ref.ResourceID != row.Id || ref.UID != row.Uid {
			return errorsx.InvalidArgument("外部交付来源身份已变化")
		}
		var source, revision string
		var objects []*unstructured.Unstructured
		source, revision, objects, err = s.discoveredSnapshot(ctx, row)
		if err != nil {
			return err
		}
		if source != app.Source {
			return errorsx.InvalidArgument("外部交付类型已改变")
		}
		return s.saveDiscoveredSnapshot(ctx, app, deployment, identity.UserId, revision, objects)
	})
	if err != nil {
		return nil, err
	}
	return s.GetClusterService(ctx, req)
}

// discoveredSnapshot 读取真实来源，并生成脱敏的资源版本快照，外部控制器继续负责发布。
func (s *ClusterServiceCase) discoveredSnapshot(ctx context.Context, row *adminv1.ResourceInfo) (string, string, []*unstructured.Unstructured, error) {
	if row.RemovedAt != "" || row.Namespace == "" {
		return "", "", nil, errorsx.InvalidArgument("外部交付资源已不存在")
	}
	source := "observed"
	switch row.ApiGroup {
	case "helm.storage":
		source = "helm"
	case "argoproj.io", "helm.toolkit.fluxcd.io", "kustomize.toolkit.fluxcd.io":
		source = "gitops"
	}
	result, err := s.monitor.ReadResourceManifest(ctx, task.ManifestTarget{ClusterID: parseApplicationID(row.ClusterId), Group: row.ApiGroup, Version: row.ApiVersion, Resource: row.ApiResource, Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, UID: row.Uid})
	if err != nil {
		return "", "", nil, err
	}
	if result.ManagedByApplication {
		return "", "", nil, errorsx.InvalidArgument("资源已由平台应用管理")
	}
	revision := result.SourceRevision
	if source == "helm" {
		revision = result.HelmRevision
	}
	if revision == "" {
		return "", "", nil, errorsx.InvalidArgument("外部交付版本尚未可用")
	}
	var objects []*unstructured.Unstructured
	objects, err = externalSnapshotResources(row, result.YAML, source, revision)
	return source, revision, objects, err
}

// saveDiscoveredSnapshot 保存或复用同一外部来源版本，更新登记实例的已观测版本。
func (s *ClusterServiceCase) saveDiscoveredSnapshot(ctx context.Context, app *models.ClusterService, deployment *models.ClusterServiceDeployment, user int64, revision string, objects []*unstructured.Unstructured) error {
	versionName := revision
	if len(versionName) > 64 {
		versionName = fmt.Sprintf("sha256-%x", sha256.Sum256([]byte(revision)))[:64]
	}
	q := s.versions.Query(ctx).ClusterServiceVersion
	version, err := q.WithContext(ctx).Where(q.ClusterServiceID.Eq(app.ID), q.Version.Eq(versionName)).Take()
	var id int64
	if errors.Is(err, gorm.ErrRecordNotFound) {
		var created *adminv1.ClusterServiceVersion
		created, err = s.saveApplicationResourceVersion(ctx, &models.ClusterServiceVersion{ClusterServiceID: app.ID, Version: versionName, Status: 1, CreatedBy: user, UpdatedBy: user}, objects)
		if err != nil {
			return err
		}
		id = parseApplicationID(created.Id)
		now := time.Now()
		_, err = q.WithContext(ctx).Where(q.ID.Eq(id)).Updates(map[string]any{"status": 2, "published_at": now, "updated_at": now})
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		id = version.ID
	}
	d := s.deployments.Query(ctx).ClusterServiceDeployment
	_, err = d.WithContext(ctx).Where(d.ID.Eq(deployment.ID)).Updates(map[string]any{"desired_version_id": id, "current_version_id": id, "updated_by": user, "updated_at": time.Now()})
	return err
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

// applicationManifestKey 派生应用资源快照的独立加密密钥。
func applicationManifestKey(ctx context.Context) ([]byte, error) {
	key := sdk.Runtime.GetKey()
	if key == nil {
		return nil, errorsx.Internal("应用配置加密密钥未初始化")
	}
	return key.Derive(ctx, "kratos-kube:application:manifest")
}

// applicationManifestAAD 将资源密文与所属版本及资源身份绑定。
func applicationManifestAAD(versionID int64, hash string) string {
	return fmt.Sprintf("cluster_service_config:%d:%s", versionID, hash)
}

// applicationResourceIdentity 计算资源身份，外部观测快照保留实际命名空间。
func applicationResourceIdentity(obj *unstructured.Unstructured) string {
	identity := []string{obj.GroupVersionKind().Group, obj.GetKind(), obj.GetName()}
	if obj.GetNamespace() != "" {
		identity = append(identity, obj.GetNamespace())
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(identity, "\x00"))))
}

// applicationVersionView 将版本记录转换为应用接口返回。
func applicationVersionView(row *models.ClusterServiceVersion) *adminv1.ClusterServiceVersion {
	result := &adminv1.ClusterServiceVersion{Id: strconv.FormatInt(row.ID, 10), ClusterServiceId: strconv.FormatInt(row.ClusterServiceID, 10), Version: row.Version, Remark: row.Remark, Digest: row.Digest, Status: row.Status, CreatedBy: strconv.FormatInt(row.CreatedBy, 10), UpdatedBy: strconv.FormatInt(row.UpdatedBy, 10), CreatedAt: row.CreatedAt.Format(time.RFC3339Nano), UpdatedAt: row.UpdatedAt.Format(time.RFC3339Nano)}
	if row.PublishedAt != nil {
		result.PublishedAt = row.PublishedAt.Format(time.RFC3339Nano)
	}
	return result
}

// applicationResourceView 显示独立清单，隐藏 Secret 的数据及注解内容。
func applicationResourceView(obj *unstructured.Unstructured, sort int32) (*adminv1.ClusterServiceResource, error) {
	result := &adminv1.ClusterServiceResource{ApiVersion: obj.GetAPIVersion(), ApiGroup: obj.GroupVersionKind().Group, Kind: obj.GetKind(), Name: obj.GetName(), IdentityHash: applicationResourceIdentity(obj), Sort: sort, Sensitive: obj.GroupVersionKind().Group == "" && obj.GetKind() == "Secret"}
	data := obj.Object
	if result.Sensitive {
		data = map[string]any{"apiVersion": obj.GetAPIVersion(), "kind": obj.GetKind(), "metadata": map[string]any{"name": obj.GetName()}}
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	var content []byte
	content, err = yaml.JSONToYAML(encoded)
	if err != nil {
		return nil, err
	}
	result.Manifest = string(content)
	return result, nil
}

// applicationRequestHash 将幂等键和已确认的请求身份绑定。
func applicationRequestHash(req *adminv1.ClusterServiceReleaseRequest, userID int64) (string, error) {
	encoded, err := json.Marshal([]any{req.ClusterServiceId, req.ClusterId, req.Namespace, req.VersionId, req.Action, req.ExpectedPlanDigest, userID})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(encoded)), nil
}

// applicationReleaseInventory 合并已知历史资源和本次可能写入资源。
func applicationReleaseInventory(release task.ApplicationRelease) []task.ApplicationResourceRef {
	result := applicationCurrentInventory(release)
	seen := make(map[string]bool, len(result))
	for _, ref := range result {
		seen[ref.APIVersion+"/"+ref.Kind+"/"+ref.Name] = true
	}
	for _, ref := range release.Previous {
		key := ref.APIVersion + "/" + ref.Kind + "/" + ref.Name
		if !seen[key] {
			result = append(result, ref)
			seen[key] = true
		}
	}
	return result
}

// applicationCurrentInventory 记录目标快照的资源身份。
func applicationCurrentInventory(release task.ApplicationRelease) []task.ApplicationResourceRef {
	result := make([]task.ApplicationResourceRef, 0, len(release.Objects))
	for _, obj := range release.Objects {
		result = append(result, task.ApplicationResourceRef{APIVersion: obj.GetAPIVersion(), Kind: obj.GetKind(), Name: obj.GetName()})
	}
	return result
}

// applicationReleaseItems 按请求语言转换逐资源提示，保留操作码和状态码。
func applicationReleaseItems(ctx context.Context, items []task.ApplicationReleaseItem) []*adminv1.ClusterServiceReleaseItem {
	result := make([]*adminv1.ClusterServiceReleaseItem, 0, len(items))
	for _, item := range items {
		result = append(result, &adminv1.ClusterServiceReleaseItem{ApiVersion: item.APIVersion, Kind: item.Kind, Name: item.Name, Action: item.Action, Status: item.Status, Message: i18n.Localize(ctx, item.Message)})
	}
	return result
}

// applicationStoredRelease 从持久化操作记录恢复幂等响应。
func applicationStoredRelease(ctx context.Context, row *models.OperationRecord, deployment *models.ClusterServiceDeployment) (*adminv1.ClusterServiceReleaseResult, error) {
	var items []task.ApplicationReleaseItem
	if row.Result != "" {
		if err := json.Unmarshal([]byte(row.Result), &items); err != nil {
			return nil, err
		}
	}
	currentVersion, message := row.ExpectedVersion, row.ErrorMessage
	if row.Status == 3 {
		currentVersion = applicationOptionalID(row.ApplicationVersionID)
		message = "全部资源操作已被集群确认"
	}
	return &adminv1.ClusterServiceReleaseResult{DeploymentId: strconv.FormatInt(deployment.ID, 10), OperationId: strconv.FormatInt(row.ID, 10), Status: row.Status, Message: i18n.Localize(ctx, message), Items: applicationReleaseItems(ctx, items), CurrentVersionId: currentVersion, DesiredVersionId: applicationOptionalID(row.ApplicationVersionID), PlanAction: row.Action}, nil
}

// applicationExternal 判断应用是否由外部交付来源提供版本。
func applicationExternal(source string) bool {
	return source == "helm" || source == "gitops" || source == "observed"
}

// externalSnapshotResources 将脱敏后的多资源投影拆分保存，保留外部资源的命名空间。
func externalSnapshotResources(row *adminv1.ResourceInfo, manifest, source, revision string) ([]*unstructured.Unstructured, error) {
	var objects []*unstructured.Unstructured
	decoder := kubeyaml.NewYAMLOrJSONDecoder(strings.NewReader(manifest), 4096)
	var err error
	for {
		obj := &unstructured.Unstructured{}
		err = decoder.Decode(&obj.Object)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errorsx.Internal("外部来源清单无效")
		}
		if len(obj.Object) == 0 {
			continue
		}
		if obj.GetAPIVersion() == "" || obj.GetKind() == "" || obj.GetName() == "" {
			return nil, errorsx.Internal("外部来源清单无效")
		}
		for _, key := range []string{"uid", "resourceVersion", "creationTimestamp", "managedFields", "ownerReferences", "generation"} {
			unstructured.RemoveNestedField(obj.Object, "metadata", key)
		}
		objects = append(objects, obj)
	}
	if source == "helm" {
		root := &unstructured.Unstructured{}
		root.SetAPIVersion("helm.storage/v1")
		root.SetKind("HelmRelease")
		root.SetName(row.Name)
		root.SetNamespace(row.Namespace)
		objects = append([]*unstructured.Unstructured{root}, objects...)
	}
	if len(objects) == 0 {
		return nil, errorsx.Internal("外部来源清单无效")
	}
	objects[0].SetAnnotations(map[string]string{"kratos-kube.io/source-revision": revision, "kratos-kube.io/source-namespace": row.Namespace})
	return objects, nil
}
