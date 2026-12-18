package v1

import (
	"strings"
	"testing"

	"github.com/liujitcn/kratos-kit/transport/mcp"
)

// TestRegisterMCPReadOnlyCatalog 验证管理端 MCP 目录只注册查询和证据工具。
func TestRegisterMCPReadOnlyCatalog(t *testing.T) {
	server := mcp.NewServer()
	(Services{}).RegisterMCP(server)
	tools := server.MCPServer().ListTools()

	for _, name := range []string{
		"manager_admin_v1_issue_service_page_issue",
		"manager_admin_v1_issue_service_get_issue",
		"manager_admin_v1_issue_service_get_issue_context",
		"manager_admin_v1_resource_info_service_page_resource_info",
		"manager_admin_v1_resource_event_service_page_resource_event",
		"manager_admin_v1_resource_change_service_page_resource_change",
	} {
		if tools[name] == nil {
			t.Fatalf("MCP tool %q is not registered", name)
		}
	}
	for name := range tools {
		if strings.Contains(name, "read_pod_log") || strings.Contains(name, "read_resource_manifest") {
			t.Fatalf("sensitive MCP tool %q must not be in the default catalog", name)
		}
	}
}
