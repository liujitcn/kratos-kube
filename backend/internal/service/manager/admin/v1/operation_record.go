package v1

import (
	"context"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
)

// OperationRecordService 提供operation_record管理服务。
type OperationRecordService struct {
	adminv1.UnimplementedOperationRecordServiceServer
	biz *admin.OperationRecordCase
}

// NewOperationRecordService 创建业务服务。
func NewOperationRecordService(biz *admin.OperationRecordCase) *OperationRecordService {
	return &OperationRecordService{biz: biz}
}

// PageOperationRecord 分页查询授权记录。
func (s *OperationRecordService) PageOperationRecord(ctx context.Context, req *adminv1.PageOperationRecordRequest) (*adminv1.PageOperationRecordResponse, error) {
	return s.biz.PageOperationRecord(ctx, req)
}

// GetOperationRecord 查询授权记录详情。
func (s *OperationRecordService) GetOperationRecord(ctx context.Context, req *adminv1.GetOperationRecordRequest) (*adminv1.OperationRecord, error) {
	return s.biz.GetOperationRecord(ctx, req)
}

// CreateManifest 创建部署资源并记录操作审计。
func (s *OperationRecordService) CreateManifest(ctx context.Context, req *adminv1.CreateManifestRequest) (*adminv1.OperationRecord, error) {
	return s.biz.CreateManifest(ctx, req)
}

// RunWorkloadOperation 保存审计并执行工作负载操作。
func (s *OperationRecordService) RunWorkloadOperation(ctx context.Context, req *adminv1.RunWorkloadOperationRequest) (*adminv1.OperationRecord, error) {
	return s.biz.RunWorkloadOperation(ctx, req)
}
