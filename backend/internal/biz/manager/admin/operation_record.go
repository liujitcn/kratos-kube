package admin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-core/server/requestmeta"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/i18n"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"gorm.io/gen"
	"gorm.io/gen/field"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// OperationRecordCase 提供operation_record业务查询。
type OperationRecordCase struct {
	*biz.BaseCase
	clusterInfoRepo     *gendata.ClusterInfoRepository
	operationRecordRepo *gendata.OperationRecordRepository
	resourceInfoRepo    *gendata.ResourceInfoRepository
	platform            *data.PlatformReferences
	monitor             *task.MonitorTask
}

// NewOperationRecordCase 创建业务查询。
func NewOperationRecordCase(
	baseCase *biz.BaseCase,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	operationRecordRepo *gendata.OperationRecordRepository,
	resourceInfoRepo *gendata.ResourceInfoRepository,
	platform *data.PlatformReferences,
	monitor *task.MonitorTask,
) *OperationRecordCase {
	return &OperationRecordCase{
		BaseCase:            baseCase,
		clusterInfoRepo:     clusterInfoRepo,
		operationRecordRepo: operationRecordRepo,
		resourceInfoRepo:    resourceInfoRepo,
		platform:            platform,
		monitor:             monitor,
	}
}

// PageOperationRecord 分页查询授权记录。
func (s *OperationRecordCase) PageOperationRecord(ctx context.Context, req *adminv1.PageOperationRecordRequest) (*adminv1.PageOperationRecordResponse, error) {
	rows, total, err := pageRows[adminv1.OperationRecord](ctx, s.BaseCase, new(s.operationRecordRepo.Query(ctx).OperationRecord.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, operationrecordRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, Status: req.Status, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageOperationRecordResponse{OperationRecords: rows, Total: total}, nil
}

// GetOperationRecord 查询指定授权记录。
func (s *OperationRecordCase) GetOperationRecord(ctx context.Context, req *adminv1.GetOperationRecordRequest) (*adminv1.OperationRecord, error) {
	row, err := getRow[adminv1.OperationRecord](ctx, s.BaseCase, new(s.operationRecordRepo.Query(ctx).OperationRecord.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, operationrecordRead, req.GetId())
	if err != nil {
		return nil, err
	}
	if row.OperationLogId == "" && row.RequestId != "" && row.TraceId != "" {
		var ids []int64
		ids, err = s.platform.OperationLogIDs(ctx, row.TenantId, row.CreatedBy, row.RequestId, row.TraceId)
		if err != nil {
			return nil, err
		}
		if len(ids) == 1 {
			row.OperationLogId = strconv.FormatInt(ids[0], 10)
		}
	}
	return row, nil
}

var operationrecordRead = readSpec{
	table:          models.TableNameOperationRecord,
	project:        false,
	softDelete:     false,
	includeRetired: true,
	filters:        []string{"tenant_id", "cluster_id", "kind", "namespace", "status"},
	search:         []string{"name", "kind", "api_group", "action"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  r.operation_key,
  r.request_hash,
  r.request_id,
  r.trace_id,
  COALESCE(CAST(r.operation_log_id AS CHAR),'') AS operation_log_id,
  r.target_type,
  COALESCE(CAST(r.resource_id AS CHAR),'') AS resource_id,
  r.resource_uid,
  r.api_group,
  r.kind,
  r.namespace,
  r.name,
  r.action,
  r.expected_version,
  COALESCE(CAST(r.params AS CHAR),'') AS params,
  COALESCE(CAST(r.result AS CHAR),'') AS result,
  r.error_message,
  r.status,
  COALESCE(CAST(r.created_by AS CHAR),'') AS created_by,
  COALESCE(CAST(r.updated_by AS CHAR),'') AS updated_by,
  COALESCE(CAST(r.started_at AS CHAR),'') AS started_at,
  COALESCE(CAST(r.completed_at AS CHAR),'') AS completed_at,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at`,
}

// CreateManifest 在已授权集群创建单个部署资源并保存审计结果。
func (s *OperationRecordCase) CreateManifest(ctx context.Context, req *adminv1.CreateManifestRequest) (*adminv1.OperationRecord, error) {
	if !operationKeyPattern.MatchString(req.OperationKey) {
		return nil, errorsx.InvalidArgument("操作标识无效")
	}
	cluster, err := getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), nil, clusterinfoRead, req.ClusterId)
	if err != nil {
		return nil, err
	}
	var identity *authdata.UserTokenPayload
	var tenantID int64
	identity, tenantID, _, err = authorizeProject(ctx, s.BaseCase, s.platform, cluster.TenantId, cluster.ProjectId)
	if err != nil {
		return nil, err
	}
	var clusterID int64
	clusterID, err = positiveID(cluster.Id)
	if err != nil {
		return nil, err
	}
	var obj *unstructured.Unstructured
	var gvk schema.GroupVersionKind
	obj, gvk, err = task.ParseCreateManifest(req.Namespace, req.ManifestContentSecret)
	if err != nil {
		return nil, errorsx.InvalidArgument(err.Error())
	}
	manifestDigest := fmt.Sprintf("%x", sha256.Sum256([]byte(req.ManifestContentSecret)))
	var requestData []byte
	requestData, err = json.Marshal(map[string]any{"cluster_id": clusterID, "namespace": req.Namespace, "manifest_hash": manifestDigest, "action": "create", "user_id": identity.UserId})
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(requestData))
	params := fmt.Sprintf(`{"manifest_hash":"%s","manifest_bytes":%d}`, manifestDigest, len(req.ManifestContentSecret))
	now := time.Now().UTC().Truncate(time.Millisecond)
	values := map[string]any{"tenant_id": tenantID, "cluster_id": clusterID, "operation_key": req.OperationKey, "request_hash": hash, "request_id": requestmeta.RequestID(ctx), "trace_id": requestmeta.TraceID(ctx), "target_type": 5, "api_group": gvk.Group, "kind": gvk.Kind, "namespace": obj.GetNamespace(), "name": obj.GetName(), "action": "create", "params": params, "status": 2, "created_by": identity.UserId, "updated_by": identity.UserId, "started_at": now}
	return s.runRecordedOperation(ctx, tenantID, req.OperationKey, hash, values, func(execution context.Context) task.WorkloadOutcome {
		if cluster.Status != 1 {
			return task.WorkloadOutcome{Status: 4, Message: "集群已停用"}
		}
		return s.monitor.CreateManifestOperation(execution, clusterID, obj)
	})
}

var operationKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// RunWorkloadOperation 验证授权、持久化幂等请求并执行一次受控的滚动重启或扩缩容。
func (s *OperationRecordCase) RunWorkloadOperation(ctx context.Context, req *adminv1.RunWorkloadOperationRequest) (*adminv1.OperationRecord, error) {
	if !operationKeyPattern.MatchString(req.OperationKey) || req.ExpectedVersion == "" || len(req.ExpectedVersion) > 128 || (req.Action != "scale" && req.Action != "restart") || (req.Action == "scale" && (req.Replicas == nil || *req.Replicas < 0)) || (req.Action == "restart" && req.Replicas != nil) {
		return nil, errorsx.InvalidArgument("操作参数无效")
	}
	row, err := getRow[adminv1.ResourceInfo](ctx, s.BaseCase, new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourceinfoRead, req.ResourceId)
	if err != nil {
		return nil, err
	}
	if row.ApiGroup != "apps" || row.ApiVersion != "v1" || !slices.Contains([]string{"Deployment", "StatefulSet", "DaemonSet"}, row.Kind) || (req.Action == "scale" && row.Kind == "DaemonSet") {
		return nil, errorsx.InvalidArgument("资源不支持此操作")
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
	var clusterID int64
	clusterID, err = positiveID(row.ClusterId)
	if err != nil {
		return nil, err
	}
	var resourceID int64
	resourceID, err = positiveID(row.Id)
	if err != nil {
		return nil, err
	}
	var requestData []byte
	requestData, err = json.Marshal(map[string]any{"resource_id": req.ResourceId, "uid": row.Uid, "action": req.Action, "version": req.ExpectedVersion, "replicas": req.Replicas, "user_id": identity.UserId})
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(requestData))
	now := time.Now().UTC().Truncate(time.Millisecond)
	var params []byte
	params, err = json.Marshal(map[string]any{"replicas": req.Replicas, "restart_at": now.Format(time.RFC3339Nano)})
	if err != nil {
		return nil, err
	}
	values := map[string]any{"tenant_id": tenantID, "cluster_id": clusterID, "operation_key": req.OperationKey, "request_hash": hash, "request_id": requestmeta.RequestID(ctx), "trace_id": requestmeta.TraceID(ctx), "target_type": 1, "resource_id": resourceID, "resource_uid": row.Uid, "api_group": row.ApiGroup, "kind": row.Kind, "namespace": row.Namespace, "name": row.Name, "action": req.Action, "expected_version": req.ExpectedVersion, "params": string(params), "status": 2, "created_by": identity.UserId, "updated_by": identity.UserId, "started_at": now}
	return s.runRecordedOperation(ctx, tenantID, req.OperationKey, hash, values, func(execution context.Context) task.WorkloadOutcome {
		if row.RemovedAt != "" || row.ResourceVersion != req.ExpectedVersion || cluster.Status != 1 {
			return task.WorkloadOutcome{Status: 4, Message: "资源索引已变化，请刷新后重试"}
		}
		return s.monitor.RunWorkloadOperation(execution, task.WorkloadOperation{ClusterID: clusterID, Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, UID: row.Uid, Version: req.ExpectedVersion, Action: req.Action, Replicas: req.GetReplicas(), StartedAt: now})
	})
}

// runRecordedOperation 先持久化幂等审计，再执行一次集群操作并保存结果。
func (s *OperationRecordCase) runRecordedOperation(ctx context.Context, tenantID int64, operationKey, hash string, values map[string]any, execute func(context.Context) task.WorkloadOutcome) (*adminv1.OperationRecord, error) {
	err := new(s.operationRecordRepo.Query(ctx).OperationRecord.WithContext(ctx).DO).Unscoped().Create(&values)
	if err != nil {
		var duplicate *mysql.MySQLError
		if !errors.As(err, &duplicate) || duplicate.Number != 1062 {
			return nil, err
		}
		var query gen.Dao
		query, err = readQuery(ctx, s.BaseCase, new(s.operationRecordRepo.Query(ctx).OperationRecord.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, operationrecordRead)
		if err != nil {
			return nil, err
		}
		var records []*adminv1.OperationRecord
		err = query.Select(field.NewUnsafeFieldRaw(operationrecordRead.projection)).Where(field.NewUnsafeFieldRaw("r.tenant_id=? AND r.operation_key=?", tenantID, operationKey)).Limit(1).Scan(&records)
		if err != nil {
			return nil, err
		}
		if len(records) == 0 || records[0].RequestHash != hash {
			return nil, errorsx.InvalidArgument("操作标识已被使用")
		}
		localizeRow(ctx, records[0])
		return records[0], nil
	}
	var id string
	id, err = createdConfigID(values)
	if err != nil {
		return nil, err
	}
	execution, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	outcome := execute(execution)
	var resultData []byte
	resultData, err = json.Marshal(map[string]any{"resource_version": outcome.Version, "message": outcome.Message})
	if err != nil {
		return nil, err
	}
	updates := map[string]any{"status": outcome.Status, "result": string(resultData), "error_message": "", "completed_at": time.Now()}
	if outcome.Status != 3 {
		updates["error_message"] = outcome.Message
	}
	if outcome.UID != "" {
		updates["resource_uid"] = outcome.UID
	}
	saveCtx, saveCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer saveCancel()
	_, err = new(s.operationRecordRepo.Query(saveCtx).OperationRecord.WithContext(saveCtx).DO).Unscoped().Where(field.NewUnsafeFieldRaw("id=? AND status=2", id)).Updates(updates)
	if err != nil {
		return nil, err
	}
	return s.GetOperationRecord(saveCtx, &adminv1.GetOperationRecordRequest{Id: id})
}

// localizeOperationResult 兼容单次操作对象和应用发布数组，仅翻译消息，旧格式原样返回。
func localizeOperationResult(ctx context.Context, result string) string {
	if !strings.Contains(result, `"message"`) {
		return result
	}
	decoder := json.NewDecoder(strings.NewReader(result))
	decoder.UseNumber()
	var raw any
	err := decoder.Decode(&raw)
	if err != nil || !json.Valid([]byte(result)) {
		return result
	}
	items, isList := raw.([]any)
	if !isList {
		items = []any{raw}
	}
	changed := false
	for _, item := range items {
		fields, isObject := item.(map[string]any)
		if !isObject {
			continue
		}
		message, isText := fields["message"].(string)
		if !isText {
			continue
		}
		if translated := i18n.Localize(ctx, message); translated != message {
			fields["message"] = translated
			changed = true
		}
	}
	if !changed {
		return result
	}
	var encoded []byte
	encoded, err = json.Marshal(raw)
	if err != nil {
		return result
	}
	return string(encoded)
}
