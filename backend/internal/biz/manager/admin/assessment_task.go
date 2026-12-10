package admin

import (
	"context"
	"encoding/json"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"gorm.io/gen/field"
	utilversion "k8s.io/apimachinery/pkg/util/version"
)

// AssessmentTaskCase 提供assessment_task业务查询。
type AssessmentTaskCase struct {
	*biz.BaseCase
	assessmentItemRepo *gendata.AssessmentItemRepository
	assessmentTaskRepo *gendata.AssessmentTaskRepository
	clusterInfoRepo    *gendata.ClusterInfoRepository
	resourceInfoRepo   *gendata.ResourceInfoRepository
	tx                 gendata.Transaction
	platform           *data.PlatformReferences
	monitor            *task.MonitorTask
}

// NewAssessmentTaskCase 创建业务查询。
func NewAssessmentTaskCase(
	baseCase *biz.BaseCase,
	assessmentItemRepo *gendata.AssessmentItemRepository,
	assessmentTaskRepo *gendata.AssessmentTaskRepository,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	resourceInfoRepo *gendata.ResourceInfoRepository,
	tx gendata.Transaction,
	platform *data.PlatformReferences,
	monitor *task.MonitorTask,
) *AssessmentTaskCase {
	return &AssessmentTaskCase{
		BaseCase:           baseCase,
		assessmentItemRepo: assessmentItemRepo,
		assessmentTaskRepo: assessmentTaskRepo,
		clusterInfoRepo:    clusterInfoRepo,
		resourceInfoRepo:   resourceInfoRepo,
		tx:                 tx,
		platform:           platform,
		monitor:            monitor,
	}
}

// PageAssessmentTask 分页查询授权记录。
func (s *AssessmentTaskCase) PageAssessmentTask(ctx context.Context, req *adminv1.PageAssessmentTaskRequest) (*adminv1.PageAssessmentTaskResponse, error) {
	rows, total, err := pageRows[adminv1.AssessmentTask](ctx, s.BaseCase, new(s.assessmentTaskRepo.Query(ctx).AssessmentTask.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, assessmenttaskRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, ClusterId: req.ClusterId, Namespace: req.Namespace, Kind: req.Kind, Keyword: req.Keyword, Status: req.Status, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageAssessmentTaskResponse{AssessmentTasks: rows, Total: total}, nil
}

// GetAssessmentTask 查询指定授权记录。
func (s *AssessmentTaskCase) GetAssessmentTask(ctx context.Context, req *adminv1.GetAssessmentTaskRequest) (*adminv1.AssessmentTask, error) {
	return getRow[adminv1.AssessmentTask](ctx, s.BaseCase, new(s.assessmentTaskRepo.Query(ctx).AssessmentTask.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, assessmenttaskRead, req.GetId())
}

// RunAssessment 保存显式评估任务，调用集群检查能力后事务写入评估明细。
func (s *AssessmentTaskCase) RunAssessment(ctx context.Context, req *adminv1.RunAssessmentRequest) (*adminv1.AssessmentTask, error) {
	cluster, err := getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), nil, clusterinfoRead, req.ClusterId)
	if err != nil {
		return nil, err
	}
	if cluster.Status != 1 {
		return nil, errorsx.InvalidArgument("集群未启用")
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
	now := time.Now()
	values := map[string]any{"tenant_id": tenantID, "cluster_id": clusterID, "assessment_type": req.AssessmentType, "rule_version": "kube-kit-v0.0.3", "status": 2, "created_by": identity.UserId, "started_at": now}
	targetUID, namespace := "", ""
	switch req.AssessmentType {
	case 1:
		var target *utilversion.Version
		target, err = utilversion.ParseGeneric(req.TargetVersion)
		if err != nil || target.Major() != 1 || req.ResourceId != "" {
			return nil, errorsx.InvalidArgument("升级目标版本无效")
		}
		values["target_version"] = req.TargetVersion
	case 2:
		var resource *adminv1.ResourceInfo
		resource, err = getRow[adminv1.ResourceInfo](ctx, s.BaseCase, new(s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).DO).Unscoped(), s.clusterInfoRepo, resourceinfoRead, req.ResourceId)
		if err != nil {
			return nil, err
		}
		if resource.ClusterId != cluster.Id || resource.RemovedAt != "" || req.TargetVersion != "" {
			return nil, errorsx.InvalidArgument("诊断目标无效")
		}
		targetUID, namespace = resource.Uid, resource.Namespace
		values["resource_id"], values["resource_uid"], values["api_group"], values["kind"], values["name"], values["namespace"] = resource.Id, resource.Uid, resource.ApiGroup, resource.Kind, resource.Name, resource.Namespace
	default:
		return nil, errorsx.InvalidArgument("评估类型无效")
	}
	err = new(s.assessmentTaskRepo.Query(ctx).AssessmentTask.WithContext(ctx).DO).Unscoped().Create(&values)
	if err != nil {
		return nil, err
	}
	var id string
	id, err = createdConfigID(values)
	if err != nil {
		return nil, err
	}
	assessCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	var report task.AssessmentReport
	report, err = s.monitor.AssessCluster(assessCtx, clusterID, req.TargetVersion, targetUID, namespace)
	status, message := 3, ""
	if err != nil {
		status, message = 4, "评估未完成，请检查集群连接及读取权限"
	}
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer finishCancel()
	err = s.tx.Transaction(finishCtx, func(ctx context.Context) error {
		counts := map[int]int{}
		for _, finding := range report.Findings {
			counts[finding.Result]++
			row := map[string]any{"tenant_id": tenantID, "cluster_id": clusterID, "assessment_id": id, "resource_uid": finding.UID, "api_group": finding.APIGroup, "kind": finding.Kind, "namespace": finding.Namespace, "name": finding.Name, "check_code": finding.Code, "category": finding.Category, "severity": finding.Severity, "result": finding.Result, "message": finding.Message}
			err = new(s.assessmentItemRepo.Query(ctx).AssessmentItem.WithContext(ctx).DO).Unscoped().Create(row)
			if err != nil {
				return err
			}
		}
		var coverage []byte
		coverage, err = json.Marshal(report.Coverage)
		if err != nil {
			return err
		}
		var summary []byte
		summary, err = json.Marshal(counts)
		if err != nil {
			return err
		}
		_, err = new(s.assessmentTaskRepo.Query(ctx).AssessmentTask.WithContext(ctx).DO).Unscoped().Where(field.NewUnsafeFieldRaw("id=? AND tenant_id=?", id, tenantID)).Updates(map[string]any{"current_version": report.CurrentVersion, "coverage": string(coverage), "summary": string(summary), "status": status, "error_message": message, "completed_at": time.Now(), "updated_at": time.Now()})
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAssessmentTask(finishCtx, &adminv1.GetAssessmentTaskRequest{Id: id})
}

var assessmenttaskRead = readSpec{
	table:          models.TableNameAssessmentTask,
	project:        false,
	softDelete:     false,
	includeRetired: true,
	filters:        []string{"tenant_id", "cluster_id", "kind", "namespace", "status"},
	search:         []string{"name", "kind", "api_group"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.cluster_id AS CHAR),'') AS cluster_id,
  r.assessment_type,
  COALESCE(CAST(r.resource_id AS CHAR),'') AS resource_id,
  r.resource_uid,
  r.api_group,
  r.kind,
  r.name,
  COALESCE(CAST(r.namespace AS CHAR),'') AS namespace,
  r.current_version,
  r.target_version,
  r.rule_version,
  COALESCE(CAST(r.coverage AS CHAR),'') AS coverage,
  COALESCE(CAST(r.summary AS CHAR),'') AS summary,
  r.status,
  r.error_message,
  COALESCE(CAST(r.created_by AS CHAR),'') AS created_by,
  COALESCE(CAST(r.started_at AS CHAR),'') AS started_at,
  COALESCE(CAST(r.completed_at AS CHAR),'') AS completed_at,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at`,
}
