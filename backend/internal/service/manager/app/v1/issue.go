package v1

import (
	"context"

	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
)

// IssueService 提供移动端 Issue 查询接口。
type IssueService struct {
	appv1.UnimplementedIssueServiceServer
	query *app.IssueCase
}

// NewIssueService 创建移动端 Issue 查询服务。
func NewIssueService(query *app.IssueCase) *IssueService {
	return &IssueService{query: query}
}

// ListIssue 分页查询当前用户可见的 Issue 摘要。
func (s *IssueService) ListIssue(ctx context.Context, req *appv1.ListIssueRequest) (*appv1.ListIssueResponse, error) {
	return s.query.ListIssue(ctx, req)
}

// GetIssue 查询当前用户可见的 Issue 摘要。
func (s *IssueService) GetIssue(ctx context.Context, req *appv1.GetIssueRequest) (*appv1.IssueOverview, error) {
	return s.query.GetIssue(ctx, req)
}
