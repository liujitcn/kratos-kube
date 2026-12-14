package app

import (
	"testing"

	"github.com/liujitcn/kratos-kit/auth/data"
)

// TestProjectScope 验证项目范围只来自当前登录身份。
func TestProjectScope(t *testing.T) {
	identity := &data.UserTokenPayload{TenantId: 21, TenantProjects: []data.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	if !allowsProject(identity, 21, 42) || allowsProject(identity, 21, 43) || allowsProject(identity, 22, 42) {
		t.Fatal("项目访问范围未正确隔离")
	}
	identity.TenantProjects = nil
	if allowsProject(identity, 21, 42) {
		t.Fatal("空项目权限不应允许访问")
	}
}
