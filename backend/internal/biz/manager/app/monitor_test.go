package app

import (
	"testing"

	authdata "github.com/liujitcn/kratos-kit/auth/data"
)

// TestProjectScope 验证项目范围只来自当前登录身份。
func TestProjectScope(t *testing.T) {
	identity := &authdata.UserTokenPayload{TenantId: 21, TenantProjects: []authdata.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	if !allowsProject(identity, 21, 42) || allowsProject(identity, 21, 43) || allowsProject(identity, 22, 42) {
		t.Fatal("项目访问范围未正确隔离")
	}
	identity.TenantProjects = nil
	if allowsProject(identity, 21, 42) {
		t.Fatal("空项目权限不应允许访问")
	}
}

// TestMonitorView 验证查询视图只覆盖受支持的资源类型。
func TestMonitorView(t *testing.T) {
	for _, view := range []string{"resources", "workloads", "issues", "nodes", "namespaces", "events", "timeline", "alerts", "active_alerts", "helm", "gitops", "release", "topology"} {
		if _, ok := monitorViews[view]; !ok {
			t.Fatalf("缺少查询视图 %s", view)
		}
	}
	if _, ok := monitorViews["invalid"]; ok {
		t.Fatal("非法视图不应注册")
	}
}
