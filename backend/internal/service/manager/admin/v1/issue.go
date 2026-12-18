package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// IssueService 提供 集群洞察 Issue 查询服务。
type IssueService struct {
	adminv1.UnimplementedIssueServiceServer
	biz *admin.IssueCase
}

// NewIssueService 创建 Issue 查询服务。
func NewIssueService(biz *admin.IssueCase) *IssueService {
	return &IssueService{biz: biz}
}

// PageIssue 分页查询当前用户可见的 Issue。
func (s *IssueService) PageIssue(ctx context.Context, req *adminv1.PageIssueRequest) (*adminv1.PageIssueResponse, error) {
	return s.biz.PageIssue(ctx, req)
}

// GetIssue 查询指定 Issue。
func (s *IssueService) GetIssue(ctx context.Context, req *adminv1.GetIssueRequest) (*adminv1.Issue, error) {
	return s.biz.GetIssue(ctx, req)
}

// GetIssueContext 查询指定 Issue 的有界证据上下文。
func (s *IssueService) GetIssueContext(ctx context.Context, req *adminv1.GetIssueContextRequest) (*adminv1.IssueContext, error) {
	return s.biz.GetIssueContext(ctx, req)
}

// ExportIssueContext 导出经过权限和预算限制的 Issue 调查证据包。
func (s *IssueService) ExportIssueContext(ctx context.Context, req *adminv1.ExportIssueContextRequest) (*adminv1.IssueContextExport, error) {
	return s.biz.ExportIssueContext(ctx, req)
}

// UpdateIssueHandling 更新 Issue 的人工处理状态。
func (s *IssueService) UpdateIssueHandling(ctx context.Context, req *adminv1.UpdateIssueHandlingRequest) (*adminv1.Issue, error) {
	return s.biz.UpdateIssueHandling(ctx, req)
}
