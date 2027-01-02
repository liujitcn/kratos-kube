package data

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	_const "github.com/liujitcn/kratos-core/const"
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

// MenuTitles 批量读取当前菜单已有的非主语言标题，未启用的语言保留菜单原文。
func (r *PlatformReferences) MenuTitles(ctx context.Context, locale string, ids []int64) (map[int64]string, error) {
	var rows []struct {
		TargetID int64
		Name     string
	}
	err := r.translations(ctx, locale).Select("t.target_id, t.name").
		Where("t.target_key = ? AND t.target_id IN ?", "base_menu.meta.title", ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	titles := make(map[int64]string, len(rows))
	for _, row := range rows {
		titles[row.TargetID] = row.Name
	}
	return titles, nil
}

// DictLabels 按移动端字典返回的值匹配译文，保持选项值和顺序不变。
func (r *PlatformReferences) DictLabels(ctx context.Context, locale, code string) (map[string]string, error) {
	var rows []struct {
		Value string
		Name  string
	}
	err := r.translations(ctx, locale).Select("i.value, t.name").
		Joins("JOIN base_dict_item i ON i.id=t.target_id AND i.deleted_at=0 AND i.status=1").
		Joins("JOIN base_dict d ON d.id=i.dict_id AND d.deleted_at=0 AND d.status=1").
		Where("t.target_key = ? AND d.code = ?", "base_dict_item.label", code).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	labels := make(map[string]string, len(rows))
	for _, row := range rows {
		labels[row.Value] = row.Name
	}
	return labels, nil
}

// translations 限定为语言管理中已启用的非主语言及非空译文。
func (r *PlatformReferences) translations(ctx context.Context, locale string) *gorm.DB {
	return r.db.WithContext(ctx).Table("base_i18n t").
		Joins("JOIN base_language l ON l.language_code=t.locale AND l.status=1 AND l.deleted_at=0 AND l.is_primary=false").
		Where("t.locale = ? AND t.name <> ''", locale)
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

// ApplicationAccess 核对版本预检或自动升级所需的按钮、有效组织关系及两侧项目权限。
func (r *PlatformReferences) ApplicationAccess(ctx context.Context, user, tenant, project, clusterProject int64, automatic bool) (int64, error) {
	var account struct {
		TenantID, RoleID, PostID, DeptID int64
		TenantCode, RoleCode, Menus      string
	}
	db := r.db.WithContext(ctx)
	err := db.Table("base_user u").Select("u.tenant_id,u.role_id,p.id post_id,u.dept_id,t.code tenant_code,r.code role_code,r.menus").
		Joins("JOIN base_role r ON r.id=u.role_id AND r.tenant_id=u.tenant_id AND r.status=1 AND r.deleted_at=0").
		Joins("JOIN base_dept d ON d.id=u.dept_id AND d.tenant_id=u.tenant_id AND d.status=1 AND d.deleted_at=0").
		Joins("LEFT JOIN base_post p ON p.id=u.post_id AND p.tenant_id=u.tenant_id AND p.status=1 AND p.deleted_at=0").
		Joins("JOIN base_tenant t ON t.id=u.tenant_id AND t.status=1 AND t.deleted_at=0").
		Joins("JOIN base_tenant target ON target.id=? AND target.status=1 AND target.deleted_at=0", tenant).
		Where("u.id=? AND u.status=1 AND u.deleted_at=0", user).Take(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, errorsx.PermissionDenied("应用操作授权账号不可用")
	}
	if err != nil {
		return 0, err
	}
	required := []string{"kube:application:version", "kube:operation:deploy"}
	denied := "版本预检需要维护应用版本和部署应用权限"
	if automatic {
		required = append(required, "kube:application:auto-upgrade")
		denied = "自动升级需要同时具备自动升级、维护应用版本和部署应用权限"
	}
	buttons := db.Table("base_menu").Where("type=3 AND path IN ? AND status=1 AND deleted_at=0", required)
	// 平台管理员拥有全部项目，但只有超级管理员无需单独分配按钮。
	platform := account.TenantCode == kitgorm.DefaultTenantCode
	if !platform || account.RoleCode != _const.BASE_ROLE_CODE_SUPER {
		var menuIDs []int64
		if err = json.Unmarshal([]byte(account.Menus), &menuIDs); err != nil {
			return 0, errorsx.PermissionDenied(denied)
		}
		buttons = buttons.Where("id IN ?", menuIDs)
	}
	var count int64
	err = buttons.Distinct("path").Count(&count).Error
	if err != nil {
		return 0, err
	}
	if count != int64(len(required)) {
		return 0, errorsx.PermissionDenied(denied)
	}
	if platform && (account.RoleCode == _const.BASE_ROLE_CODE_SUPER || account.RoleCode == _const.BASE_ROLE_CODE_ADMIN) {
		return account.TenantID, nil
	}
	if account.TenantID != tenant && (!platform || account.RoleCode == _const.BASE_ROLE_CODE_TENANT) {
		return 0, errorsx.PermissionDenied("无项目操作权限")
	}
	if account.RoleCode == _const.BASE_ROLE_CODE_TENANT {
		return account.TenantID, nil
	}
	var grants []string
	err = db.Table("base_tenant_project_grant").Where("tenant_id=? AND subject_id>0 AND ((subject_type=1 AND subject_id=?) OR (subject_type=2 AND subject_id=?) OR (subject_type=3 AND subject_id=?) OR (subject_type=4 AND subject_id=?))", tenant, account.PostID, account.RoleID, account.DeptID, user).Pluck("project_id", &grants).Error
	if err != nil {
		return 0, err
	}
	var allowed []int64
	for _, grant := range grants {
		var ids []int64
		if err = json.Unmarshal([]byte(grant), &ids); err != nil || ids == nil || slices.ContainsFunc(ids, func(id int64) bool {
			return id < 0 || id > 9007199254740991 || id == 0 && len(ids) != 1
		}) {
			return 0, errorsx.PermissionDenied("无项目操作权限")
		}
		allowed = append(allowed, ids...)
	}
	if !slices.Contains(allowed, int64(0)) && (!slices.Contains(allowed, project) || !slices.Contains(allowed, clusterProject)) {
		return 0, errorsx.PermissionDenied("无项目操作权限")
	}
	return account.TenantID, nil
}
