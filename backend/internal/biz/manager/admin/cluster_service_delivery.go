package admin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-core/server/requestmeta"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/i18n"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"gorm.io/gen"
	"gorm.io/gorm"
	"k8s.io/apimachinery/pkg/util/validation"
)

// ClusterServiceDeliveryCase 管理应用部署实例及历史发布记录。
type ClusterServiceDeliveryCase struct {
	*ClusterServiceCase
	operations *data.OperationRecordRepository
	monitor    *task.MonitorTask
	resources  *ResourceInfoCase
}

// NewClusterServiceDeliveryCase 创建应用发布业务。
func NewClusterServiceDeliveryCase(applications *ClusterServiceCase, operations *data.OperationRecordRepository, monitor *task.MonitorTask, resources *ResourceInfoCase) *ClusterServiceDeliveryCase {
	return &ClusterServiceDeliveryCase{ClusterServiceCase: applications, operations: operations, monitor: monitor, resources: resources}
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
func (s *ClusterServiceDeliveryCase) PreviewClusterServiceRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*adminv1.ClusterServiceReleaseResult, error) {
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
func (s *ClusterServiceDeliveryCase) RunClusterServiceRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*adminv1.ClusterServiceReleaseResult, error) {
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
func (s *ClusterServiceDeliveryCase) completeRelease(ctx context.Context, prepared *applicationReleaseRequest, record *models.OperationRecord, outcome task.ApplicationReleaseOutcome) (*adminv1.ClusterServiceReleaseResult, error) {
	deployment := prepared.deployment
	currentVersion := deployment.CurrentVersionID
	status := int32(4)
	if outcome.Status == 3 {
		currentVersion = prepared.versionID
		status = 3
		if prepared.versionID == 0 {
			status = 6
		}
	} else if outcome.Status == 6 {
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
func (s *ClusterServiceDeliveryCase) prepareRelease(ctx context.Context, req *adminv1.ClusterServiceReleaseRequest) (*applicationReleaseRequest, error) {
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
func (s *ClusterServiceDeliveryCase) expireApplicationRelease(ctx context.Context, deployment *models.ClusterServiceDeployment) error {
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
func (s *ClusterServiceDeliveryCase) ListClusterServiceReleases(ctx context.Context, req *adminv1.ListClusterServiceReleasesRequest) (*adminv1.ListClusterServiceReleasesResponse, error) {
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
func (s *ClusterServiceDeliveryCase) authorizedDeployment(ctx context.Context, id int64) (*models.ClusterServiceDeployment, error) {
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
