package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// AssessmentItemService 提供assessment_item管理服务。
type AssessmentItemService struct {
	adminv1.UnimplementedAssessmentItemServiceServer
	biz *admin.AssessmentItemCase
}

// NewAssessmentItemService 创建业务服务。
func NewAssessmentItemService(biz *admin.AssessmentItemCase) *AssessmentItemService {
	return &AssessmentItemService{biz: biz}
}

// PageAssessmentItem 分页查询授权记录。
func (s *AssessmentItemService) PageAssessmentItem(ctx context.Context, req *adminv1.PageAssessmentItemRequest) (*adminv1.PageAssessmentItemResponse, error) {
	return s.biz.PageAssessmentItem(ctx, req)
}

// GetAssessmentItem 查询授权记录详情。
func (s *AssessmentItemService) GetAssessmentItem(ctx context.Context, req *adminv1.GetAssessmentItemRequest) (*adminv1.AssessmentItem, error) {
	return s.biz.GetAssessmentItem(ctx, req)
}
