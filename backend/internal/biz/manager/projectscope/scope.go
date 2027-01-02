// Package projectscope 统一管理端和监控端的租户项目授权。
package projectscope

import (
	"context"
	"slices"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"gorm.io/gen"
	"gorm.io/gen/field"
)

// Allows 验证目标项目是否在用户的授权范围内。
func Allows(identity *authdata.UserTokenPayload, tenant, project int64) bool {
	if identity.UserId <= 0 {
		return false
	}
	if IsPlatformAdmin(identity) {
		return true
	}
	for _, scope := range identity.TenantProjects {
		if scope.TenantId == tenant && (slices.Contains(scope.ProjectId, int64(0)) || slices.Contains(scope.ProjectId, project)) {
			return true
		}
	}
	return false
}

// Query 将认证声明中的租户项目权限转换成数据库查询条件。
func Query(ctx context.Context, baseCase *biz.BaseCase, query gen.Dao, alias string) (gen.Dao, error) {
	identity, err := baseCase.GetAuthInfo(ctx)
	if err != nil || identity == nil || identity.UserId <= 0 {
		return nil, errorsx.Unauthenticated("用户认证失败")
	}
	query = query.Where(field.NewUnsafeFieldRaw(data.ActiveProjectCondition(alias)))
	if IsPlatformAdmin(identity) {
		return query, nil
	}
	conditions := []field.Expr{field.NewUnsafeFieldRaw("1=0")}
	for _, scope := range identity.TenantProjects {
		if slices.Contains(scope.ProjectId, int64(0)) {
			conditions = append(conditions, field.NewUnsafeFieldRaw(alias+".tenant_id=?", scope.TenantId))
		} else if len(scope.ProjectId) > 0 {
			conditions = append(conditions, field.NewUnsafeFieldRaw(alias+".tenant_id=? AND "+alias+".project_id IN ?", scope.TenantId, scope.ProjectId))
		}
	}
	return query.Where(field.Or(conditions...)), nil
}

// IsPlatformAdmin 判断底座平台管理角色。
func IsPlatformAdmin(identity *authdata.UserTokenPayload) bool {
	return identity.TenantCode == gorm.DefaultTenantCode && (identity.RoleCode == "super" || identity.RoleCode == "admin")
}
