package projectscope

import (
	"testing"

	authdata "github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/database/gorm"
)

// TestAllows 验证项目授权绑定租户，通配授权和平台管理员范围互相独立。
func TestAllows(t *testing.T) {
	user := authdata.UserTokenPayload{UserId: 42, TenantCode: "ordinary", RoleCode: "admin", TenantProjects: []authdata.TenantProjectScope{{TenantId: 1, ProjectId: []int64{5}}, {TenantId: 2, ProjectId: []int64{0}}}}
	if !Allows(&user, 1, 5) || !Allows(&user, 2, 10) || Allows(&user, 1, 10) || Allows(&user, 3, 5) {
		t.Fatal("项目权限越界")
	}
	user.TenantCode = gorm.DefaultTenantCode
	if !Allows(&user, 3, 5) {
		t.Fatal("平台管理员不可用")
	}
	user.UserId = 0
	if Allows(&user, 1, 5) {
		t.Fatal("匿名请求不应获得授权")
	}
}
