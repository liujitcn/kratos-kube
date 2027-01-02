package admin

import (
	"bytes"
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
	"sync"
	"time"

	"github.com/go-kratos/kratos/v3/log"
	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	"github.com/liujitcn/kratos-admin/backend/pkg/notification"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-core/server/requestmeta"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/liujitcn/kratos-kit/secretcrypto"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin/upgrade"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/projectscope"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/i18n"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"github.com/liujitcn/kratos-kube/backend/internal/task/rollout"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gen"
	"gorm.io/gen/field"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	v1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/validation"
	kubeyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"
)

// ClusterServiceCase 管理应用定义、版本、发现接入与发布记录。
type ClusterServiceCase struct {
	*biz.BaseCase
	services    *gendata.ClusterServiceRepository
	versions    *gendata.ClusterServiceVersionRepository
	configs     *gendata.ClusterServiceConfigRepository
	deployments *gendata.ClusterServiceDeploymentRepository
	upgrades    *gendata.ClusterServiceUpgradeRepository
	clusters    *gendata.ClusterInfoRepository
	tx          gendata.Transaction
	platform    *data.PlatformReferences
	operations  *gendata.OperationRecordRepository
	monitor     *task.MonitorTask
	resources   *ResourceInfoCase
	upgradeNow  func() time.Time
	releases    sync.WaitGroup
}

// NewClusterServiceCase 创建应用管理业务。
func NewClusterServiceCase(
	baseCase *biz.BaseCase,
	services *gendata.ClusterServiceRepository,
	versions *gendata.ClusterServiceVersionRepository,
	configs *gendata.ClusterServiceConfigRepository,
	deployments *gendata.ClusterServiceDeploymentRepository,
	upgrades *gendata.ClusterServiceUpgradeRepository,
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
		upgrades:    upgrades,
		clusters:    clusters,
		tx:          tx,
		platform:    platform,
		operations:  operations,
		monitor:     monitor,
		resources:   resources,
		upgradeNow:  time.Now,
	}
}

var clusterServiceRead = readSpec{table: models.TableNameClusterService, project: true, softDelete: true, filters: []string{"tenant_id", "project_id"}, search: []string{"code", "name"}, projection: "CAST(r.id AS CHAR) AS id, CAST(r.tenant_id AS CHAR) AS tenant_id, CAST(r.project_id AS CHAR) AS project_id, r.code, r.name, r.remark, r.source, r.status, CAST(r.created_by AS CHAR) AS created_by, CAST(r.updated_by AS CHAR) AS updated_by, CAST(r.created_at AS CHAR) AS created_at, CAST(r.updated_at AS CHAR) AS updated_at"}

// PageClusterService 分页查询授权项目中的平台应用。
func (s *ClusterServiceCase) PageClusterService(ctx context.Context, req *adminv1.PageClusterServiceRequest) (*adminv1.PageClusterServiceResponse, error) {
	query := s.services.Query(ctx).ClusterService
	spec := clusterServiceRead
	spec.projection += ", (SELECT v.version FROM cluster_service_version v WHERE v.cluster_service_id=r.id AND v.status=2 AND v.deleted_at=0 ORDER BY v.id DESC LIMIT 1) AS latest_version"
	rows, total, err := pageRows[adminv1.ClusterService](ctx, s.BaseCase, new(query.WithContext(ctx).DO).Unscoped(), s.clusters, spec, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, Keyword: req.Keyword, PageNum: int64(req.PageNum), PageSize: int64(req.PageSize)})
	if err != nil {
		return nil, err
	}
	response := &adminv1.PageClusterServiceResponse{Applications: rows, Total: total}
	if len(rows) == 0 {
		return response, nil
	}
	ids := make([]int64, 0, len(rows))
	applications := make(map[int64]*adminv1.ClusterService, len(rows))
	for _, row := range rows {
		id := parseApplicationID(row.Id)
		ids = append(ids, id)
		applications[id] = row
	}
	var deployments gen.Dao
	deployments, err = s.visibleDeployments(ctx, ids)
	if err != nil {
		return nil, err
	}
	var counts []struct {
		ClusterServiceID int64
		Total            int32
	}
	err = deployments.Where(field.NewUnsafeFieldRaw("d.status<>6")).Select(field.NewUnsafeFieldRaw("d.cluster_service_id, COUNT(*) AS total")).Group(field.NewUnsafeFieldRaw("d.cluster_service_id")).Scan(&counts)
	if err != nil {
		return nil, err
	}
	for _, count := range counts {
		applications[count.ClusterServiceID].DeploymentCount = count.Total
	}
	return response, nil
}

// visibleDeployments 按已授权的应用集合查询同租户、且目标项目可见的部署实例。
func (s *ClusterServiceCase) visibleDeployments(ctx context.Context, ids []int64) (gen.Dao, error) {
	query := new(s.deployments.Query(ctx).ClusterServiceDeployment.WithContext(ctx).DO).Unscoped().As("d").
		Join(s.services.Query(ctx).ClusterService.As("a"), field.NewUnsafeFieldRaw("a.id=d.cluster_service_id AND a.deleted_at=0")).
		Join(s.clusters.Query(ctx).ClusterInfo.As("c"), field.NewUnsafeFieldRaw("c.id=d.cluster_id AND c.tenant_id=a.tenant_id AND c.deleted_at=0")).
		Where(field.NewUnsafeFieldRaw("d.cluster_service_id IN ?", ids))
	return projectscope.Query(ctx, s.BaseCase, query, "c")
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
	var deploymentQuery gen.Dao
	deploymentQuery, err = s.visibleDeployments(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	var deployments []*models.ClusterServiceDeployment
	err = deploymentQuery.Select(field.NewUnsafeFieldRaw("d.*")).Order(field.NewUnsafeFieldRaw("d.id DESC")).Scan(&deployments)
	if err != nil {
		return nil, err
	}
	var policies []*models.ClusterServiceUpgrade
	if len(deployments) > 0 && !applicationExternal(application.Source) {
		ids := make([]int64, 0, len(deployments))
		for _, deployment := range deployments {
			ids = append(ids, deployment.ID)
		}
		upgrades := s.upgrades.Query(ctx).ClusterServiceUpgrade
		if policies, err = upgrades.WithContext(ctx).Where(upgrades.ApplicationID.Eq(id), upgrades.DeploymentID.In(ids...)).Find(); err != nil {
			return nil, err
		}
	}
	states := make(map[int64]*adminv1.ClusterServiceUpgradeState, len(policies))
	for _, row := range policies {
		policy := &adminv1.ClusterServiceUpgradePolicy{}
		if err = json.Unmarshal([]byte(row.Policy), policy); err != nil {
			return nil, err
		}
		policy.Enabled = row.Enabled
		state := &adminv1.ClusterServiceUpgradeState{Policy: policy, CurrentImage: row.CurrentImage, LatestTag: row.LatestTag, CandidateVersionId: applicationOptionalID(row.CandidateVersionID), Phase: row.Phase, Revision: applicationOptionalID(row.Revision), Message: i18n.Localize(ctx, row.Message)}
		if row.CheckedAt != nil {
			state.CheckedAt = row.CheckedAt.Format(time.RFC3339Nano)
		}
		states[row.DeploymentID] = state
	}
	for _, deployment := range deployments {
		view := &adminv1.ClusterServiceDeployment{AutoUpgrade: states[deployment.ID], Id: strconv.FormatInt(deployment.ID, 10), ClusterServiceId: application.Id, ClusterId: strconv.FormatInt(deployment.ClusterID, 10), Namespace: deployment.Namespace, DesiredVersionId: applicationOptionalID(deployment.DesiredVersionID), CurrentVersionId: applicationOptionalID(deployment.CurrentVersionID), OperationId: applicationOptionalID(deployment.OperationID), Status: deployment.Status, CreatedAt: deployment.CreatedAt.Format(time.RFC3339Nano), UpdatedAt: deployment.UpdatedAt.Format(time.RFC3339Nano)}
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
			var draft *applicationDraft
			draft, err = s.buildDraft(ctx, row, identity.UserId, &adminv1.SaveClusterServiceVersionRequest{ClusterServiceId: id, Version: req.InitialVersion, ManifestContentSecret: req.ManifestContentSecret, ReplaceResources: true})
			if err != nil {
				return err
			}
			_, err = s.saveApplicationResourceVersion(ctx, draft.version, draft.objects)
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
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, errorsx.ResourceNotFound("应用不存在或无访问权限")
	}
	if err != nil {
		return nil, nil, err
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

// SaveClusterServiceVersion 对完整草稿执行集群预检，仅在确认同一计划且复检通过后写入版本。
func (s *ClusterServiceCase) SaveClusterServiceVersion(ctx context.Context, req *adminv1.SaveClusterServiceVersionRequest) (*adminv1.ClusterServiceVersion, error) {
	if !req.PreviewOnly && req.ExpectedPlanDigest == "" {
		return nil, errorsx.InvalidArgument("部署计划已经变更，请重新预检")
	}
	var prepared *applicationReleaseRequest
	var draft *applicationDraft
	var err error
	prepare := func(ctx context.Context) error {
		prepared, err = s.prepareReleaseTarget(ctx, req.ClusterServiceId, req.ClusterId, req.Namespace)
		if err != nil {
			return err
		}
		if prepared.application.Status != 1 {
			return errorsx.InvalidArgument("应用已停用")
		}
		if _, err = s.platform.ApplicationAccess(ctx, prepared.userID, prepared.application.TenantID, prepared.application.ProjectID, prepared.clusterProjectID, false); err != nil {
			return err
		}
		draft, err = s.buildDraft(ctx, prepared.application, prepared.userID, req)
		if err != nil {
			return err
		}
		prepared.release.Version = draft.version.Version
		prepared.release.Objects = draft.objects
		prepared.digest, err = applicationDraftDigest(ctx, prepared, req)
		if err != nil {
			return err
		}
		if !req.PreviewOnly && !hmac.Equal([]byte(req.ExpectedPlanDigest), []byte(prepared.digest)) {
			return errorsx.InvalidArgument("部署计划已经变更，请重新预检")
		}
		return nil
	}
	if err = s.tx.Transaction(ctx, prepare); err != nil {
		return nil, err
	}
	// 集群请求在事务外执行，避免等待 API Server 时占用应用行锁。
	outcome := s.monitor.RunApplicationRelease(ctx, prepared.release, true)
	if req.PreviewOnly {
		preview := &adminv1.ClusterServiceReleaseResult{Status: int32(outcome.Status), Message: i18n.Localize(ctx, outcome.Message), Items: applicationReleaseItems(ctx, outcome.Items)}
		if outcome.Status == 3 {
			preview.PlanDigest = prepared.digest
		}
		return &adminv1.ClusterServiceVersion{Preview: preview}, nil
	}
	if outcome.Status != 3 {
		return nil, errorsx.InvalidArgument(outcome.Message)
	}
	var result *adminv1.ClusterServiceVersion
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		// 复检期间草稿、基础资源或部署记录可能已被其他用户修改。
		if err = prepare(ctx); err != nil {
			return err
		}
		result, err = s.saveApplicationResourceVersion(ctx, draft.version, draft.objects)
		return err
	})
	return result, err
}

// applicationDraft 是尚未持久化的完整版本，保留资源使用服务端解密后的原始配置。
type applicationDraft struct {
	version *models.ClusterServiceVersion
	objects []*unstructured.Unstructured
}

// buildDraft 合并基础版本的保留资源和新清单，供版本预检和保存共用。
func (s *ClusterServiceCase) buildDraft(ctx context.Context, app *models.ClusterService, user int64, req *adminv1.SaveClusterServiceVersionRequest) (*applicationDraft, error) {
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
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorsx.ResourceNotFound("应用草稿不存在")
		}
		if err != nil {
			return nil, err
		}
		if version.Status != 1 || version.Digest != req.ExpectedDigest {
			return nil, errorsx.InvalidArgument("版本已发布或草稿已经变更，请刷新")
		}
		baseID = version.ID
	} else if req.BaseVersionId != "" {
		var base *models.ClusterServiceVersion
		base, err = q.WithContext(ctx).Where(q.ID.Eq(parseApplicationID(req.BaseVersionId)), q.ClusterServiceID.Eq(app.ID)).Take()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorsx.ResourceNotFound("基础版本不存在")
		}
		if err != nil {
			return nil, err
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
	if len(objects) == 0 {
		return nil, errorsx.InvalidArgument("应用版本没有资源配置")
	}
	if len(objects) > 200 {
		return nil, errorsx.InvalidArgument("应用资源数量超过限制")
	}
	version.Version, version.Remark, version.UpdatedBy = req.Version, req.Remark, user
	return &applicationDraft{version: version, objects: objects}, nil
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
	var version *models.ClusterServiceVersion
	var resources []applicationResourceSnapshot
	var err error
	err = s.tx.Transaction(ctx, func(txCtx context.Context) error {
		version, err = s.readApplicationVersion(txCtx, req.Id)
		if err != nil {
			return err
		}
		if req.ExpectedDigest != "" && version.Digest != req.ExpectedDigest {
			return errorsx.Conflict("版本已发布或草稿已经变更，请刷新")
		}
		resources, err = s.loadApplicationResources(txCtx, version.ID)
		return err
	})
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
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errorsx.ResourceNotFound("应用版本不存在或无访问权限")
	}
	if err != nil {
		return nil, err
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
	application      *models.ClusterService
	deployment       *models.ClusterServiceDeployment
	versionID        int64
	clusterProjectID int64
	userID           int64
	digest           string
	release          task.ApplicationRelease
}

// PreviewClusterServiceRelease 预检已授权的应用发布目标与资源差异。
func (s *ClusterServiceCase) PreviewClusterServiceRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*adminv1.ClusterServiceReleaseResult, error) {
	if strings.HasPrefix(req.Action, "auto_") {
		return s.upgradeCommand(ctx, req, true)
	}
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

// RunClusterServiceRelease 提交发布意图后返回执行中状态，使用原操作标识重放请求可查询结果。
func (s *ClusterServiceCase) RunClusterServiceRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*adminv1.ClusterServiceReleaseResult, error) {
	if !operationKeyPattern.MatchString(req.OperationKey) || req.ExpectedPlanDigest == "" {
		return nil, errorsx.InvalidArgument("缺少确认过的部署计划或操作标识")
	}
	if strings.HasPrefix(req.Action, "auto_") {
		return s.upgradeCommand(ctx, req, false)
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
		// 手工发布后需重新确认基线，尤其不能让定时任务马上覆盖人工回滚。
		upgrades := s.upgrades.Query(ctx).ClusterServiceUpgrade
		if _, err = upgrades.WithContext(ctx).Where(upgrades.DeploymentID.Eq(deployment.ID), upgrades.Enabled.Is(true)).Updates(map[string]any{"enabled": false, "revision": upgrades.Revision.Add(1), "phase": "disabled", "message": "", "candidate_version_id": 0}); err != nil {
			return err
		}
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
	// 事务已经提交，重放同一操作只会走上面的记录查询，不再启动第二次发布。
	execution := context.WithoutCancel(ctx)
	s.releases.Go(func() { s.executeRelease(execution, prepared, record) })
	return &adminv1.ClusterServiceReleaseResult{
		DeploymentId: prepared.release.DeploymentID, OperationId: applicationOptionalID(record.ID),
		Status: record.Status, PlanDigest: prepared.digest, PlanAction: record.Action,
		CurrentVersionId: record.ExpectedVersion, DesiredVersionId: applicationOptionalID(record.ApplicationVersionID),
	}, nil
}

// executeRelease 在后台完成集群变更和健康检查，结果回写使用独立超时。
func (s *ClusterServiceCase) executeRelease(ctx context.Context, prepared *applicationReleaseRequest, record *models.OperationRecord) {
	execution, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	outcome := s.monitor.RunApplicationRelease(execution, prepared.release, false)
	finalCtx, finish := context.WithTimeout(ctx, 10*time.Second)
	defer finish()
	if err := s.completeRelease(finalCtx, prepared, record, outcome); err != nil {
		log.Error("保存应用发布结果失败", "deployment_id", record.ApplicationDeploymentID, "operation_id", record.ID, "error", err)
	}
}

// completeRelease 原子结束手工发布，部分失败时保留已确认的版本和资源清单。
func (s *ClusterServiceCase) completeRelease(ctx context.Context, prepared *applicationReleaseRequest, record *models.OperationRecord, outcome task.ApplicationReleaseOutcome) error {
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
	encoded, err := json.Marshal(outcome.Items)
	if err != nil {
		return err
	}
	return s.tx.Transaction(ctx, func(ctx context.Context) error {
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
}

// WaitForReleases 在服务停止接收请求后等待已受理的手工发布完成，避免数据库提前关闭。
func (s *ClusterServiceCase) WaitForReleases() {
	s.releases.Wait()
}

// prepareReleaseTarget 校验应用和集群权限并加载历史资源，供草稿预检和已发布版本共用。
func (s *ClusterServiceCase) prepareReleaseTarget(ctx context.Context, applicationID, clusterIDText, namespace string) (*applicationReleaseRequest, error) {
	app, identity, err := s.lockApplication(ctx, applicationID)
	if err != nil {
		return nil, err
	}
	if applicationExternal(app.Source) {
		return nil, errorsx.InvalidArgument("外部应用的发布由原交付来源管理")
	}
	if len(validation.IsDNS1123Label(namespace)) > 0 {
		return nil, errorsx.InvalidArgument("命名空间无效")
	}
	var cluster *adminv1.ClusterInfo
	cluster, err = getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusters.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), s.clusters, clusterinfoRead, clusterIDText)
	if err != nil {
		return nil, err
	}
	if cluster.TenantId != strconv.FormatInt(app.TenantID, 10) || cluster.Status != 1 {
		return nil, errorsx.InvalidArgument("目标集群不可用或不属于应用租户")
	}
	clusterID := parseApplicationID(cluster.Id)
	q := s.deployments.Query(ctx).ClusterServiceDeployment
	var deployment *models.ClusterServiceDeployment
	deployment, err = q.WithContext(ctx).Where(q.ClusterServiceID.Eq(app.ID), q.ClusterID.Eq(clusterID), q.Namespace.Eq(namespace)).Take()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		deployment = &models.ClusterServiceDeployment{ClusterServiceID: app.ID, ClusterID: clusterID, Namespace: namespace, Status: 1}
	} else if err != nil {
		return nil, err
	}
	if deployment.Status == 2 && time.Since(deployment.UpdatedAt) < 5*time.Minute {
		return nil, errorsx.InvalidArgument("部署实例正在执行发布，请稍后查询结果")
	}
	prepared := &applicationReleaseRequest{application: app, deployment: deployment, clusterProjectID: parseApplicationID(cluster.ProjectId), userID: identity.UserId, release: task.ApplicationRelease{ClusterID: clusterID, Namespace: namespace, ApplicationID: applicationID, DeploymentID: strconv.FormatInt(deployment.ID, 10)}}
	if deployment.ManagedResources != "" {
		if err = json.Unmarshal([]byte(deployment.ManagedResources), &prepared.release.Previous); err != nil {
			return nil, errorsx.Internal("部署资源记录异常")
		}
	}
	return prepared, nil
}

// prepareRelease 根据已发布的版本快照及部署记录计算发布计划。
func (s *ClusterServiceCase) prepareRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*applicationReleaseRequest, error) {
	prepared, err := s.prepareReleaseTarget(ctx, req.ClusterServiceId, req.ClusterId, req.Namespace)
	if err != nil {
		return nil, err
	}
	app, deployment := prepared.application, prepared.deployment
	if deployment.Status == 2 {
		if err = s.expireApplicationRelease(ctx, deployment); err != nil {
			return nil, err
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
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorsx.ResourceNotFound("已发布的应用版本不存在")
		}
		if err != nil {
			return nil, err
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
	prepared.digest = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s:%d:%d:%d:%d:%s:%s:%s", app.ID, deployment.ClusterID, req.Namespace, deployment.ID, deployment.OperationID, deployment.CurrentVersionID, prepared.versionID, req.Action, versionDigest, deployment.ManagedResources))))
	return prepared, nil
}

// expireApplicationRelease 在应用行锁保护下结束已超时的操作，保留已确认版本和资源清单。
func (s *ClusterServiceCase) expireApplicationRelease(ctx context.Context, deployment *models.ClusterServiceDeployment) error {
	// 自动升级可能仍在等待就绪或回滚，由调度器核对实际部署后结束。
	upgrades := s.upgrades.Query(ctx).ClusterServiceUpgrade
	active, err := upgrades.WithContext(ctx).Where(upgrades.DeploymentID.Eq(deployment.ID), upgrades.OperationID.Eq(deployment.OperationID), upgrades.OperationID.Neq(0)).Count()
	if err != nil {
		return err
	}
	if active > 0 {
		return errorsx.InvalidArgument("部署实例正在执行发布，请稍后查询结果")
	}
	now := time.Now().UTC()
	operations := s.operations.Query(ctx).OperationRecord
	_, err = operations.WithContext(ctx).Where(operations.ID.Eq(deployment.OperationID), operations.Status.Eq(2)).Updates(map[string]any{"status": 6, "error_message": "发布执行结果未确认", "completed_at": now})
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
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errorsx.ResourceNotFound("部署实例不存在")
	}
	if err != nil {
		return nil, err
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

// upgradeCommand 在现有发布预检和执行权限内确认策略变更、立即检测或审批指定的已发布版本。
func (s *ClusterServiceCase) upgradeCommand(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest, preview bool) (*adminv1.ClusterServiceReleaseResult, error) {
	var result *adminv1.ClusterServiceReleaseResult
	var err error
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		var app *models.ClusterService
		var identity *authdata.UserTokenPayload
		app, identity, err = s.lockApplication(ctx, req.ClusterServiceId)
		if err != nil {
			return err
		}
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		var d *models.ClusterServiceDeployment
		d, err = q.WithContext(ctx).Where(q.ClusterServiceID.Eq(app.ID), q.ClusterID.Eq(parseApplicationID(req.ClusterId)), q.Namespace.Eq(req.Namespace)).Take()
		if err != nil || applicationExternal(app.Source) || d.CurrentVersionID == 0 || d.Status == 6 {
			return errorsx.InvalidArgument("请选择已部署的平台托管应用")
		}
		if _, err = s.authorizedDeployment(ctx, d.ID); err != nil {
			return err
		}
		c := s.clusters.Query(ctx).ClusterInfo
		var cluster *models.ClusterInfo
		cluster, err = c.WithContext(ctx).Where(c.ID.Eq(d.ClusterID), c.TenantID.Eq(app.TenantID)).Take()
		if err != nil {
			return err
		}
		var userTenantID int64
		if userTenantID, err = s.platform.ApplicationAccess(ctx, identity.UserId, app.TenantID, app.ProjectID, cluster.ProjectID, true); err != nil {
			return err
		}
		upgrades := s.upgrades.Query(ctx).ClusterServiceUpgrade
		var state *models.ClusterServiceUpgrade
		state, err = upgrades.WithContext(ctx).Where(upgrades.DeploymentID.Eq(d.ID)).Clauses(clause.Locking{Strength: "UPDATE"}).Take()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			state = &models.ClusterServiceUpgrade{ApplicationID: app.ID, DeploymentID: d.ID}
		} else if err != nil {
			return err
		}
		var raw []byte
		raw, err = json.Marshal([]any{req.ClusterServiceId, req.ClusterId, req.Namespace, req.Action, req.AutoUpgrade, req.VersionId, req.GetPolicyRevision(), identity.UserId, d.ID})
		if err != nil {
			return err
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(raw))
		if !preview {
			op := s.operations.Query(ctx).OperationRecord
			var existing *models.OperationRecord
			existing, err = op.WithContext(ctx).Where(op.TenantID.Eq(app.TenantID), op.OperationKey.Eq(req.OperationKey)).Take()
			if err == nil {
				if existing.RequestHash != hash || existing.ExpectedVersion != req.ExpectedPlanDigest {
					return errorsx.InvalidArgument("操作标识已被使用")
				}
				result = &adminv1.ClusterServiceReleaseResult{DeploymentId: applicationOptionalID(d.ID), OperationId: applicationOptionalID(existing.ID), Status: 3, PlanDigest: req.ExpectedPlanDigest, PlanAction: req.Action}
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		if d.Status == 2 || state.OperationID != 0 || req.GetPolicyRevision() != applicationOptionalID(state.Revision) {
			return errorsx.InvalidArgument("部署计划已经变更，请重新预检")
		}
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d:%d:%d", hash, d.OperationID, d.CurrentVersionID, state.Revision, state.CandidateVersionID))))
		if !preview && req.ExpectedPlanDigest != digest {
			return errorsx.InvalidArgument("部署计划已经变更，请重新预检")
		}
		now := time.Now().UTC()
		if req.Action != "auto_config" || req.GetAutoUpgrade().GetEnabled() {
			if d.Status != 3 || app.Status != 1 || cluster.Status != 1 {
				return errorsx.InvalidArgument("部署实例或应用不可用")
			}
		}
		switch req.Action {
		case "auto_config":
			if req.AutoUpgrade == nil || req.VersionId != applicationOptionalID(d.CurrentVersionID) {
				return errorsx.InvalidArgument("部署计划已经变更，请重新预检")
			}
			if err = upgrade.Validate(req.AutoUpgrade); err != nil {
				return errorsx.InvalidArgument(err.Error())
			}
			raw, err = json.Marshal(req.AutoUpgrade)
			if err != nil {
				return err
			}
			state = &models.ClusterServiceUpgrade{DeploymentID: d.ID, ApplicationID: app.ID, UserID: identity.UserId, UserTenantID: userTenantID, Revision: state.Revision, Enabled: req.AutoUpgrade.Enabled, Phase: "disabled", Policy: string(raw), BaseVersionID: d.CurrentVersionID}
			if state.Enabled {
				var objects []*unstructured.Unstructured
				objects, err = s.upgradeObjects(ctx, d.CurrentVersionID)
				if err != nil {
					return err
				}
				state.CurrentImage, err = upgrade.Target(objects, req.AutoUpgrade, "")
				if err != nil {
					return errorsx.InvalidArgument(err.Error())
				}
				if _, err = upgrade.OpenSource(app.TenantID, app.ProjectID, state.CurrentImage); err != nil {
					return errorsx.InvalidArgument(err.Error())
				}
				state.Phase = "scheduled"
			}
		case "auto_check":
			if !state.Enabled || state.Phase == "approved" || req.VersionId != applicationOptionalID(d.CurrentVersionID) || req.AutoUpgrade != nil {
				return errorsx.InvalidArgument("自动升级策略参数无效")
			}
			state.Phase = "scheduled"
		case "auto_approve":
			if !state.Enabled || state.Phase != "pending" || state.BaseVersionID != d.CurrentVersionID || state.CandidateVersionID == 0 || req.VersionId != applicationOptionalID(state.CandidateVersionID) || req.AutoUpgrade != nil {
				return errorsx.InvalidArgument("待确认的升级版本已经变化")
			}
			state.Phase = "approved"
		default:
			return errorsx.InvalidArgument("不支持的应用发布操作")
		}
		result = &adminv1.ClusterServiceReleaseResult{DeploymentId: applicationOptionalID(d.ID), Status: 3, PlanAction: req.Action, PlanDigest: digest, CurrentVersionId: applicationOptionalID(d.CurrentVersionID), DesiredVersionId: applicationOptionalID(state.CandidateVersionID)}
		if preview {
			return nil
		}
		state.Revision++
		state.NextCheckAt = now
		state.Message = ""
		if err = upgrades.WithContext(ctx).Save(state); err != nil {
			return err
		}
		record := &models.OperationRecord{TenantID: app.TenantID, ClusterID: d.ClusterID, OperationKey: req.OperationKey, RequestHash: hash, RequestID: requestmeta.RequestID(ctx), TraceID: requestmeta.TraceID(ctx), TargetType: 5, Kind: "ApplicationUpgradePolicy", Namespace: d.Namespace, Name: app.Name, ApplicationDeploymentID: d.ID, ApplicationVersionID: parseApplicationID(req.VersionId), Action: req.Action, ExpectedVersion: digest, Status: 3, Params: state.Policy, Result: "[]", CreatedBy: identity.UserId, UpdatedBy: identity.UserId, StartedAt: &now, CompletedAt: &now}
		if err = s.operations.Query(ctx).OperationRecord.WithContext(ctx).Create(record); err != nil {
			return err
		}
		result.OperationId = applicationOptionalID(record.ID)
		return nil
	})
	return result, err
}

// RunDueUpgrades 认领到期实例并返回本轮任务摘要，待审批候选只允许人工触发重新检测。
func (s *ClusterServiceCase) RunDueUpgrades(ctx context.Context) ([]string, error) {
	now := time.Now().UTC()
	upgrades := s.upgrades.Query(ctx).ClusterServiceUpgrade
	states, err := upgrades.WithContext(ctx).Where(upgrades.Enabled.Is(true), upgrades.Phase.Neq("pending"), upgrades.NextCheckAt.Lte(now)).Order(upgrades.NextCheckAt).Limit(32).Find()
	if err != nil {
		return nil, fmt.Errorf("查询到期升级实例: %w", err)
	}
	completed := 0
	var failures []error
	for _, state := range states {
		if err = ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		var claim gen.ResultInfo
		claim, err = upgrades.WithContext(ctx).Where(upgrades.DeploymentID.Eq(state.DeploymentID), upgrades.Revision.Eq(state.Revision), upgrades.Enabled.Is(true), upgrades.NextCheckAt.Lte(now)).UpdateColumn(upgrades.NextCheckAt, time.Now().UTC().Add(2*time.Minute))
		if err != nil {
			failures = append(failures, fmt.Errorf("认领部署实例 %d: %w", state.DeploymentID, err))
			continue
		}
		if claim.RowsAffected == 0 {
			continue
		}
		work, cancel := context.WithTimeout(ctx, 75*time.Second)
		err = s.advanceUpgrade(work, state)
		cancel()
		if err == nil {
			completed++
			continue
		}
		failures = append(failures, fmt.Errorf("部署实例 %d: %w", state.DeploymentID, err))
		if ctx.Err() != nil {
			break
		}
		values := map[string]any{"next_check_at": time.Now().UTC().Add(time.Minute), "message": "自动升级检测失败，请检查配置、授权和集群连接"}
		if state.OperationID == 0 && state.Phase != "approved" && state.Phase != "waiting" {
			values["phase"] = "error"
		}
		if _, err = upgrades.WithContext(ctx).Where(upgrades.DeploymentID.Eq(state.DeploymentID), upgrades.Revision.Eq(state.Revision)).Updates(values); err != nil {
			failures = append(failures, fmt.Errorf("保存部署实例 %d 的重试状态: %w", state.DeploymentID, err))
		}
	}
	return []string{fmt.Sprintf("本轮到期部署实例 %d 个，成功处理 %d 个", len(states), completed)}, errors.Join(failures...)
}

// advanceUpgrade 优先核对执行中的部署，已审批及等待窗口的候选不重新检测。
func (s *ClusterServiceCase) advanceUpgrade(ctx context.Context, state *models.ClusterServiceUpgrade) error {
	var policy adminv1.ClusterServiceUpgradePolicy
	err := json.Unmarshal([]byte(state.Policy), &policy)
	if err != nil {
		return err
	}
	q := s.deployments.Query(ctx).ClusterServiceDeployment
	var d *models.ClusterServiceDeployment
	d, err = q.WithContext(ctx).Where(q.ID.Eq(state.DeploymentID), q.ClusterServiceID.Eq(state.ApplicationID)).Take()
	if err != nil {
		return err
	}
	if state.OperationID != 0 {
		return s.observeUpgrade(ctx, state, d, &policy)
	}
	if d.Status != 3 || d.CurrentVersionID == 0 || d.CurrentVersionID != state.BaseVersionID {
		return errors.New("部署实例或应用不可用")
	}
	appQuery := s.services.Query(ctx).ClusterService
	var app *models.ClusterService
	app, err = appQuery.WithContext(ctx).Where(appQuery.ID.Eq(state.ApplicationID), appQuery.Status.Eq(1)).Where(field.NewUnsafeFieldRaw(data.ActiveProjectCondition("cluster_service"))).Take()
	if err != nil {
		return err
	}
	if applicationExternal(app.Source) {
		return errors.New("外部应用的发布由原交付来源管理")
	}
	c := s.clusters.Query(ctx).ClusterInfo
	var cluster *models.ClusterInfo
	cluster, err = c.WithContext(ctx).Where(c.ID.Eq(d.ClusterID), c.TenantID.Eq(app.TenantID), c.Status.Eq(1)).Where(field.NewUnsafeFieldRaw(data.ActiveProjectCondition("cluster_info"))).Take()
	if err != nil {
		return err
	}
	if _, err = s.platform.ApplicationAccess(ctx, state.UserID, app.TenantID, app.ProjectID, cluster.ProjectID, true); err != nil {
		return err
	}
	var source *upgrade.Source
	source, err = upgrade.OpenSource(app.TenantID, app.ProjectID, state.CurrentImage)
	if err != nil {
		return err
	}
	switch state.Phase {
	case "pending":
		return nil
	case "approved", "waiting":
		// 窗口内只发布原先冻结的候选，不重新解析浮动的仓库标签。
	default:
		var tag, image string
		tag, image, err = source.Latest(ctx, policy.Scope)
		if err != nil {
			return err
		}
		if err = s.saveUpgradeCandidate(ctx, state, &policy, tag, image); err != nil {
			return err
		}
		if state.Phase != "waiting" {
			return nil
		}
	}
	if !upgrade.InWindow(&policy, s.upgradeNow()) {
		upgrades := s.upgrades.Query(ctx).ClusterServiceUpgrade
		_, err = upgrades.WithContext(ctx).Where(upgrades.DeploymentID.Eq(state.DeploymentID), upgrades.Revision.Eq(state.Revision)).UpdateColumn(upgrades.NextCheckAt, time.Now().UTC().Add(15*time.Second))
		return err
	}
	return s.startUpgrade(ctx, state, d, app, &policy, source)
}

// upgradeObjects 读取完整加密快照，避免从前端脱敏清单反向生成版本。
func (s *ClusterServiceCase) upgradeObjects(ctx context.Context, versionID int64) ([]*unstructured.Unstructured, error) {
	resources, err := s.loadApplicationResources(ctx, versionID)
	if err != nil {
		return nil, err
	}
	objects := make([]*unstructured.Unstructured, 0, len(resources))
	for _, resource := range resources {
		objects = append(objects, resource.object)
	}
	return objects, nil
}

// saveUpgradeCandidate 持应用行锁冻结新快照，重复检测或多实例使用相同快照时复用版本。
func (s *ClusterServiceCase) saveUpgradeCandidate(ctx context.Context, state *models.ClusterServiceUpgrade, p *adminv1.ClusterServiceUpgradePolicy, tag, image string) error {
	return s.tx.Transaction(ctx, func(ctx context.Context) error {
		err := s.lockUpgrade(ctx, state)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		state.CheckedAt, state.LatestTag, state.Message = &now, tag, ""
		state.NextCheckAt = now.Add(time.Duration(p.IntervalMinutes) * time.Minute)
		state.Phase = "current"
		state.CandidateVersionID = 0
		if image != "" {
			var objects []*unstructured.Unstructured
			objects, err = s.upgradeObjects(ctx, state.BaseVersionID)
			if err != nil {
				return err
			}
			var old string
			old, err = upgrade.Target(objects, p, image)
			if err != nil || old != state.CurrentImage {
				return errors.New("镜像与已发布版本不一致")
			}
			var candidate *models.ClusterServiceVersion
			candidate, err = s.freezeUpgradeVersion(ctx, state, tag, objects)
			if err != nil {
				return err
			}
			state.CandidateVersionID = candidate.ID
			state.Phase = "waiting"
			if p.Manual {
				state.Phase = "pending"
			}
		}
		state.Revision++
		return s.upgrades.Query(ctx).ClusterServiceUpgrade.WithContext(ctx).Save(state)
	})
}

// lockUpgrade 与人工发布共用应用行锁，并校验网络请求期间的策略及基线变化。
func (s *ClusterServiceCase) lockUpgrade(ctx context.Context, state *models.ClusterServiceUpgrade) error {
	a := s.services.Query(ctx).ClusterService
	_, err := a.WithContext(ctx).Where(a.ID.Eq(state.ApplicationID), a.Status.Eq(1)).Clauses(clause.Locking{Strength: "UPDATE"}).Take()
	if err != nil {
		return err
	}
	q := s.deployments.Query(ctx).ClusterServiceDeployment
	_, err = q.WithContext(ctx).Where(q.ID.Eq(state.DeploymentID), q.ClusterServiceID.Eq(state.ApplicationID), q.CurrentVersionID.Eq(state.BaseVersionID), q.Status.Eq(3)).Take()
	if err != nil {
		return err
	}
	upgrades := s.upgrades.Query(ctx).ClusterServiceUpgrade
	_, err = upgrades.WithContext(ctx).Where(upgrades.DeploymentID.Eq(state.DeploymentID), upgrades.Enabled.Is(true), upgrades.Revision.Eq(state.Revision), upgrades.OperationID.Eq(0)).Clauses(clause.Locking{Strength: "UPDATE"}).Take()
	return err
}

// freezeUpgradeVersion 以镜像标签命名，遇到同名不同快照时使用带摘要的独立版本。
func (s *ClusterServiceCase) freezeUpgradeVersion(ctx context.Context, state *models.ClusterServiceUpgrade, tag string, objects []*unstructured.Unstructured) (*models.ClusterServiceVersion, error) {
	q := s.versions.Query(ctx).ClusterServiceVersion
	raw, err := json.Marshal(objects)
	if err != nil {
		return nil, err
	}
	var key []byte
	key, err = applicationManifestKey(ctx)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(raw)
	suffix := fmt.Sprintf("%x", mac.Sum(nil)[:8])
	for _, name := range []string{tag, tag[:min(42, len(tag))] + "-auto-" + suffix} {
		if len(name) > 64 {
			continue
		}
		var row *models.ClusterServiceVersion
		row, err = q.WithContext(ctx).Where(q.ClusterServiceID.Eq(state.ApplicationID), q.Version.Eq(name)).Take()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			now := time.Now().UTC()
			row = &models.ClusterServiceVersion{ClusterServiceID: state.ApplicationID, Version: name, Status: 2, PublishedAt: &now, CreatedBy: state.UserID, UpdatedBy: state.UserID, Remark: fmt.Sprintf("自动升级 · 基础版本 ID %d · %s", state.BaseVersionID, tag)}
			if _, err = s.saveApplicationResourceVersion(ctx, row, objects); err != nil {
				return nil, err
			}
			return row, nil
		}
		if err != nil {
			return nil, err
		}
		if row.Status != 2 {
			continue
		}
		var existing []*unstructured.Unstructured
		existing, err = s.upgradeObjects(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		var saved []byte
		saved, err = json.Marshal(existing)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(saved, raw) {
			return row, nil
		}
	}
	return nil, errors.New("自动升级版本名称冲突")
}

// startUpgrade 结合已发布的快照和目标工作负载的版本构造计划，先记录发布，再更新镜像。
func (s *ClusterServiceCase) startUpgrade(ctx context.Context, state *models.ClusterServiceUpgrade, d *models.ClusterServiceDeployment, app *models.ClusterService, p *adminv1.ClusterServiceUpgradePolicy, source *upgrade.Source) error {
	versions := s.versions.Query(ctx).ClusterServiceVersion
	rows, err := versions.WithContext(ctx).Where(versions.ClusterServiceID.Eq(app.ID), versions.Status.Eq(2), versions.ID.In(state.BaseVersionID, state.CandidateVersionID)).Find()
	if err != nil {
		return err
	}
	if len(rows) != 2 {
		return errors.New("已发布的应用版本不存在")
	}
	plan := rollout.Plan{DeploymentID: applicationOptionalID(d.ID), Namespace: d.Namespace, Workload: p.Workload, Container: p.Container, Timeout: p.TimeoutSeconds, Rollback: p.Rollback}
	for _, row := range rows {
		var objects []*unstructured.Unstructured
		objects, err = s.upgradeObjects(ctx, row.ID)
		if err != nil {
			return err
		}
		var image string
		image, err = upgrade.Target(objects, p, "")
		if err != nil {
			return err
		}
		if row.ID == state.BaseVersionID {
			plan.PreviousVersion, plan.PreviousImage = row.Version, image
		} else {
			plan.Version, plan.Image = row.Version, image
		}
	}
	if plan.PreviousImage != state.CurrentImage || !strings.HasPrefix(plan.Image, source.Repository+":"+state.LatestTag+"@") {
		return errors.New("镜像与已发布版本不一致")
	}
	// 自动升级只修改一个 Deployment，其他工作负载可能仍保留更早的版本注解。
	var refs []task.ApplicationResourceRef
	refs, err = applicationDeploymentInventory(d.ManagedResources, plan.PreviousVersion)
	if err != nil {
		return err
	}
	for _, ref := range refs {
		if ref.APIVersion == "apps/v1" && ref.Kind == "Deployment" && ref.Name == plan.Workload {
			plan.PreviousVersion = ref.Version
			break
		}
	}
	var kube kubernetes.Interface
	kube, err = s.monitor.UpgradeClient(ctx, d.ClusterID)
	if err != nil {
		return err
	}
	plan.Operation = fmt.Sprintf("kube-upgrade-%d-%d", d.ID, state.Revision)
	var target *v1.Deployment
	target, err = plan.Prepare(ctx, kube)
	preflightFailed := err != nil
	if preflightFailed {
		log.Warn("自动升级预检失败", "deployment_id", d.ID, "error", err)
	}
	now := time.Now().UTC()
	plan.Deadline = now.Add(time.Duration(p.TimeoutSeconds) * time.Second)
	var raw []byte
	raw, err = json.Marshal(&plan)
	if err != nil {
		return err
	}
	record := &models.OperationRecord{TenantID: app.TenantID, ClusterID: d.ClusterID, OperationKey: plan.Operation, RequestHash: fmt.Sprintf("%x", sha256.Sum256(raw)), TargetType: 5, Kind: "Application", Namespace: d.Namespace, Name: app.Name, ApplicationDeploymentID: d.ID, ApplicationVersionID: state.CandidateVersionID, Action: "auto_upgrade", ExpectedVersion: applicationOptionalID(state.BaseVersionID), Status: 2, Params: string(raw), Result: "[]", CreatedBy: state.UserID, UpdatedBy: state.UserID, StartedAt: &now}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		if err = s.lockUpgrade(ctx, state); err != nil {
			return err
		}
		if err = s.operations.Query(ctx).OperationRecord.WithContext(ctx).Create(record); err != nil {
			return err
		}
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		_, err = q.WithContext(ctx).Where(q.ID.Eq(d.ID)).Updates(map[string]any{"operation_id": record.ID, "desired_version_id": state.CandidateVersionID, "status": 2, "updated_by": state.UserID, "updated_at": now})
		if err != nil {
			return err
		}
		state.OperationID, state.Phase, state.Plan = record.ID, "running", string(raw)
		state.Message = ""
		state.NextCheckAt = now.Add(15 * time.Second)
		state.Revision++
		return s.upgrades.Query(ctx).ClusterServiceUpgrade.WithContext(ctx).Save(state)
	})
	if err != nil {
		return err
	}
	if preflightFailed {
		return s.finishUpgrade(ctx, state, d, &plan, p, "preflight_failed")
	}
	// 预检和事务可能跨过窗口结束时间，提交前仍可保留审批并等待下一窗口。
	if !upgrade.InWindow(p, s.upgradeNow()) {
		return s.finishUpgrade(ctx, state, d, &plan, p, "deferred")
	}
	err = plan.Apply(ctx, kube, target, false)
	if apierrors.IsForbidden(err) {
		return s.finishUpgrade(ctx, state, d, &plan, p, "failed")
	}
	// 资源版本测试失败可能表示预检后有人手工修改了部署，不能断言原版本仍在运行。
	if apierrors.IsInvalid(err) || apierrors.IsConflict(err) || apierrors.IsNotFound(err) {
		return s.finishUpgrade(ctx, state, d, &plan, p, "unknown")
	}
	// 若提交响应丢失，下一轮只核对线上状态，避免重复发布。
	return err
}

// observeUpgrade 按已记录的目标和操作核对部署，临时错误保留计划供下轮重试。
func (s *ClusterServiceCase) observeUpgrade(ctx context.Context, state *models.ClusterServiceUpgrade, d *models.ClusterServiceDeployment, p *adminv1.ClusterServiceUpgradePolicy) error {
	var plan rollout.Plan
	err := json.Unmarshal([]byte(state.Plan), &plan)
	if err != nil {
		return err
	}
	if d.Status != 2 || d.OperationID != state.OperationID || d.CurrentVersionID != state.BaseVersionID || d.DesiredVersionID != state.CandidateVersionID ||
		plan.DeploymentID != applicationOptionalID(d.ID) || plan.Namespace != d.Namespace || plan.Workload != p.Workload || plan.Container != p.Container || plan.Operation == "" {
		return errors.New("升级任务与部署记录不一致")
	}
	var kube kubernetes.Interface
	kube, err = s.monitor.UpgradeClient(ctx, d.ClusterID)
	if err != nil {
		return err
	}
	rollingBack := plan.RollingBack
	var phase string
	phase, err = plan.Observe(ctx, kube, time.Now().UTC())
	if err != nil {
		return err
	}
	if phase != "running" {
		return s.finishUpgrade(ctx, state, d, &plan, p, phase)
	}
	values := map[string]any{"next_check_at": time.Now().UTC().Add(10 * time.Second), "message": ""}
	if plan.RollingBack != rollingBack {
		var raw []byte
		raw, err = json.Marshal(&plan)
		if err != nil {
			return err
		}
		values["plan"] = string(raw)
	}
	upgrades := s.upgrades.Query(ctx).ClusterServiceUpgrade
	_, err = upgrades.WithContext(ctx).Where(upgrades.DeploymentID.Eq(d.ID), upgrades.Revision.Eq(state.Revision), upgrades.OperationID.Eq(state.OperationID)).Updates(values)
	return err
}

// finishUpgrade 原子更新发布记录、各工作负载版本及回滚结果，错过窗口时恢复审批状态。
func (s *ClusterServiceCase) finishUpgrade(ctx context.Context, state *models.ClusterServiceUpgrade, d *models.ClusterServiceDeployment, plan *rollout.Plan, p *adminv1.ClusterServiceUpgradePolicy, phase string) error {
	now := time.Now().UTC()
	message := map[string]string{"deferred": "升级窗口已结束，等待下一窗口", "preflight_failed": "升级预检未通过，请检查部署版本、滚动策略、探针和部署权限", "failed": "升级失败，原版本未变更", "rolled_back": "升级失败，已回滚并确认原版本健康", "unknown": "升级结果待核对，请检查发布记录和工作负载", "succeeded": "升级完成，目标版本已就绪"}[phase]
	status, deployStatus := int32(4), int32(3)
	current, desired := state.BaseVersionID, state.BaseVersionID
	item := task.ApplicationReleaseItem{ApplicationResourceRef: task.ApplicationResourceRef{APIVersion: "apps/v1", Kind: "Deployment", Name: plan.Workload}, Action: "apply", Status: "failed", Message: message}
	failure := message
	switch phase {
	case "deferred":
		status, item.Status = 5, "pending"
	case "succeeded":
		item.Status, failure = "succeeded", ""
		status, current, desired = 3, state.CandidateVersionID, state.CandidateVersionID
	case "unknown":
		status, deployStatus, desired = 6, 5, state.CandidateVersionID
	}
	payload, err := json.Marshal([]task.ApplicationReleaseItem{item})
	if err != nil {
		return err
	}
	operationID := state.OperationID
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		op := s.operations.Query(ctx).OperationRecord
		var record *models.OperationRecord
		record, err = op.WithContext(ctx).Where(op.ID.Eq(operationID), op.Status.Eq(2), op.ApplicationDeploymentID.Eq(state.DeploymentID)).Clauses(clause.Locking{Strength: "UPDATE"}).Take()
		if err != nil {
			return err
		}
		_, err = op.WithContext(ctx).Where(op.ID.Eq(operationID)).Updates(map[string]any{"status": status, "completed_at": now, "result": string(payload), "error_message": failure})
		if err != nil {
			return err
		}
		if phase == "rolled_back" {
			item.Status = "succeeded"
			payload, err = json.Marshal([]task.ApplicationReleaseItem{item})
			if err != nil {
				return err
			}
			rollback := &models.OperationRecord{TenantID: record.TenantID, ClusterID: record.ClusterID, OperationKey: plan.Operation + "-rollback", RequestHash: record.RequestHash, TargetType: 5, Kind: "Application", Namespace: plan.Namespace, Name: record.Name, ApplicationDeploymentID: state.DeploymentID, ApplicationVersionID: state.BaseVersionID, ExpectedVersion: applicationOptionalID(state.CandidateVersionID), Action: "auto_rollback", Status: 3, Params: state.Plan, Result: string(payload), CreatedBy: state.UserID, UpdatedBy: state.UserID, StartedAt: record.StartedAt, CompletedAt: &now}
			if err = op.WithContext(ctx).Create(rollback); err != nil {
				return err
			}
			operationID = rollback.ID
		}
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		values := map[string]any{"status": deployStatus, "current_version_id": current, "desired_version_id": desired, "operation_id": operationID, "updated_at": now}
		if phase == "succeeded" {
			var refs []task.ApplicationResourceRef
			refs, err = applicationDeploymentInventory(d.ManagedResources, plan.PreviousVersion)
			if err != nil {
				return err
			}
			for i, ref := range refs {
				if ref.APIVersion == "apps/v1" && ref.Kind == "Deployment" && ref.Name == plan.Workload {
					refs[i].Version = plan.Version
				}
			}
			var inventory []byte
			inventory, err = json.Marshal(refs)
			if err != nil {
				return err
			}
			values["managed_resources"] = string(inventory)
		}
		var updated gen.ResultInfo
		updated, err = q.WithContext(ctx).Where(q.ID.Eq(state.DeploymentID), q.OperationID.Eq(state.OperationID), q.Status.Eq(2), q.CurrentVersionID.Eq(state.BaseVersionID), q.DesiredVersionID.Eq(state.CandidateVersionID)).Updates(values)
		if err != nil {
			return err
		}
		if updated.RowsAffected != 1 {
			return errors.New("升级任务与部署记录不一致")
		}
		state.Revision++
		state.OperationID, state.Phase, state.Message, state.Plan = 0, phase, message, ""
		state.NextCheckAt = now.Add(time.Duration(p.IntervalMinutes) * time.Minute)
		switch phase {
		case "succeeded":
			state.BaseVersionID, state.CurrentImage, state.CandidateVersionID = current, plan.Image, 0
		case "deferred":
			state.Phase, state.NextCheckAt = "waiting", now.Add(15*time.Second)
			if p.Manual {
				state.Phase = "approved"
			}
		default:
			// 失败后暂停，避免重复推送同一个不可用镜像。
			state.Enabled = false
		}
		return s.upgrades.Query(ctx).ClusterServiceUpgrade.WithContext(ctx).Save(state)
	})
	if err != nil || !p.Notify || phase == "deferred" {
		return err
	}
	_, err = notification.Publish(ctx, notification.Message{TenantID: state.UserTenantID, CategoryCode: "KUBE_ALERT", Title: "应用自动升级 · " + plan.Workload, Content: plan.Namespace + " / " + plan.PreviousVersion + " → " + plan.Version + " · " + message, Audiences: []notification.Audience{{Type: basev1.MessageAudienceType_MESSAGE_AUDIENCE_TYPE_USER, ID: state.UserID}}, Source: "kube.upgrade", IdempotencyKey: plan.Operation})
	if err != nil {
		log.Error("自动升级通知失败", "deployment_id", state.DeploymentID, "error", err)
	}
	return nil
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

// applicationDraftDigest 将成功预检限定到当前用户、草稿快照、目标和已有部署，避免暴露敏感清单的明文摘要。
func applicationDraftDigest(ctx context.Context, prepared *applicationReleaseRequest, req *adminv1.SaveClusterServiceVersionRequest) (string, error) {
	key, err := applicationManifestKey(ctx)
	if err != nil {
		return "", err
	}
	digest := hmac.New(sha256.New, key)
	err = json.NewEncoder(digest).Encode([]any{
		"version-preview", prepared.userID, req.Id, req.BaseVersionId, req.ExpectedDigest, req.Remark,
		prepared.deployment.OperationID, prepared.deployment.CurrentVersionID, prepared.release,
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", digest.Sum(nil)), nil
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

// applicationDeploymentInventory 为尚未分开记录版本的旧清单补齐上次整批发布的版本。
func applicationDeploymentInventory(raw, version string) ([]task.ApplicationResourceRef, error) {
	var refs []task.ApplicationResourceRef
	if err := json.Unmarshal([]byte(raw), &refs); err != nil {
		return nil, errorsx.Internal("部署资源记录异常")
	}
	for i, ref := range refs {
		if ref.APIVersion == "apps/v1" && ref.Kind == "Deployment" && ref.Version == "" {
			refs[i].Version = version
		}
	}
	return refs, nil
}

// applicationCurrentInventory 记录整批发布确认的资源身份和 Deployment 版本。
func applicationCurrentInventory(release task.ApplicationRelease) []task.ApplicationResourceRef {
	result := make([]task.ApplicationResourceRef, 0, len(release.Objects))
	for _, obj := range release.Objects {
		ref := task.ApplicationResourceRef{APIVersion: obj.GetAPIVersion(), Kind: obj.GetKind(), Name: obj.GetName()}
		if ref.APIVersion == "apps/v1" && ref.Kind == "Deployment" {
			ref.Version = release.Version
		}
		result = append(result, ref)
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
