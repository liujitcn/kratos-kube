package admin

import (
	"testing"

	authdata "github.com/liujitcn/kratos-kit/auth/data"
)

// TestProjectPermission 验证访问声明限定到正确的租户和项目。
func TestProjectPermission(t *testing.T) {
	identity := &authdata.UserTokenPayload{UserId: 1, TenantId: 21, TenantProjects: []authdata.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}, {TenantId: 22, ProjectId: []int64{0}}}}
	for _, tc := range []struct {
		tenant, project int64
		want            bool
	}{{21, 42, true}, {21, 43, false}, {22, 99, true}, {23, 42, false}} {
		if got := projectAllowed(identity, tc.tenant, tc.project); got != tc.want {
			t.Errorf("租户 %d 项目 %d: %t", tc.tenant, tc.project, got)
		}
	}
	identity.TenantProjects = nil
	if projectAllowed(identity, 21, 42) {
		t.Fatal("空项目权限不可访问")
	}
}
