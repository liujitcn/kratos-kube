package v1

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// ClusterCredentialService 提供cluster_credential管理服务。
type ClusterCredentialService struct {
	adminv1.UnimplementedClusterCredentialServiceServer
	biz *admin.ClusterCredentialCase
}

// NewClusterCredentialService 创建业务服务。
func NewClusterCredentialService(biz *admin.ClusterCredentialCase) *ClusterCredentialService {
	return &ClusterCredentialService{biz: biz}
}

// PageClusterCredential 分页查询授权记录。
func (s *ClusterCredentialService) PageClusterCredential(ctx context.Context, req *adminv1.PageClusterCredentialRequest) (*adminv1.PageClusterCredentialResponse, error) {
	return s.biz.PageClusterCredential(ctx, req)
}

// GetClusterCredential 查询授权记录详情。
func (s *ClusterCredentialService) GetClusterCredential(ctx context.Context, req *adminv1.GetClusterCredentialRequest) (*adminv1.ClusterCredential, error) {
	return s.biz.GetClusterCredential(ctx, req)
}

// SaveClusterCredential 新增或更新业务配置。
func (s *ClusterCredentialService) SaveClusterCredential(ctx context.Context, req *adminv1.SaveClusterCredentialRequest) (*adminv1.ClusterCredential, error) {
	return s.biz.SaveClusterCredential(ctx, req)
}

// DeleteClusterCredential 删除业务配置。
func (s *ClusterCredentialService) DeleteClusterCredential(ctx context.Context, req *adminv1.DeleteClusterCredentialRequest) (*emptypb.Empty, error) {
	return s.biz.DeleteClusterCredential(ctx, req)
}
