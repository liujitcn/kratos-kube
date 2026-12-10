package data

import (
	"context"

	"github.com/liujitcn/kratos-core/errorsx"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"gorm.io/gorm"
)

// PlatformReferences 提供底座管理模块的只读关联校验。
type PlatformReferences struct{ db *gorm.DB }

// NewPlatformReferences 创建底座关联查询入口。
func NewPlatformReferences(databases map[string]*kitgorm.Client) (*PlatformReferences, error) {
	client := databases[kitgorm.DefaultClientName]
	if client == nil || client.DB == nil {
		return nil, errorsx.Internal("默认数据库客户端不存在")
	}
	return &PlatformReferences{db: client.DB}, nil
}

// CountProject 统计租户下已启用的指定项目。
func (r *PlatformReferences) CountProject(ctx context.Context, tenantID, projectID int64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Table("base_tenant_project").Where("id=? AND tenant_id=? AND status=1 AND deleted_at=0", projectID, tenantID).Count(&count).Error
	return count, err
}

// GetProjectIdentity 查询集群对应的底座项目名称和编码。
func (r *PlatformReferences) GetProjectIdentity(ctx context.Context, tenantID, projectID int64) (string, string, error) {
	var project struct {
		Code string
		Name string
	}
	err := r.db.WithContext(ctx).Table("base_tenant_project").Select("code", "name").Where("id=? AND tenant_id=? AND status=1 AND deleted_at=0", projectID, tenantID).Take(&project).Error
	return project.Code, project.Name, err
}

// CountUsers 统计租户下已启用的指定用户。
func (r *PlatformReferences) CountUsers(ctx context.Context, tenantID int64, ids []int64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Table("base_user").Where("tenant_id=? AND id IN ? AND status=1 AND deleted_at=0", tenantID, ids).Count(&count).Error
	return count, err
}

// CountMessageCategory 统计已启用的指定消息分类。
func (r *PlatformReferences) CountMessageCategory(ctx context.Context, id string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Table("base_message_category").Where("id=? AND status=1 AND deleted_at=0", id).Count(&count).Error
	return count, err
}

// OperationLogIDs 查询操作记录对应的底座审计日志标识。
func (r *PlatformReferences) OperationLogIDs(ctx context.Context, tenantID, userID, requestID, traceID string) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Table("base_operation_log").Where("tenant_id=? AND user_id=? AND request_id=? AND trace_id=? AND resource_type=?", tenantID, userID, requestID, traceID, "operation_record").Limit(2).Pluck("id", &ids).Error
	return ids, err
}

// ActiveProjectCondition 生成集群相关记录所属底座项目仍启用的查询条件，表别名由内部查询固定提供。
func ActiveProjectCondition(alias string) string {
	return "EXISTS (SELECT 1 FROM base_tenant_project p WHERE p.id=" + alias + ".project_id AND p.tenant_id=" + alias + ".tenant_id AND p.status=1 AND p.deleted_at=0)"
}
