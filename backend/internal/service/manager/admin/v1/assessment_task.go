package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// AssessmentTaskService 提供assessment_task管理服务。
type AssessmentTaskService struct {
	adminv1.UnimplementedAssessmentTaskServiceServer
	biz *admin.AssessmentTaskCase
}

// NewAssessmentTaskService 创建业务服务。
func NewAssessmentTaskService(biz *admin.AssessmentTaskCase) *AssessmentTaskService {
	return &AssessmentTaskService{biz: biz}
}

// PageAssessmentTask 分页查询授权记录。
func (s *AssessmentTaskService) PageAssessmentTask(ctx context.Context, req *adminv1.PageAssessmentTaskRequest) (*adminv1.PageAssessmentTaskResponse, error) {
	return s.biz.PageAssessmentTask(ctx, req)
}

// GetAssessmentTask 查询授权记录详情。
func (s *AssessmentTaskService) GetAssessmentTask(ctx context.Context, req *adminv1.GetAssessmentTaskRequest) (*adminv1.AssessmentTask, error) {
	return s.biz.GetAssessmentTask(ctx, req)
}

// RunAssessment 执行项目集群升级评估或指定资源诊断。
func (s *AssessmentTaskService) RunAssessment(ctx context.Context, req *adminv1.RunAssessmentRequest) (*adminv1.AssessmentTask, error) {
	return s.biz.RunAssessment(ctx, req)
}
