package v1

import (
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/liujitcn/kratos-kit/transport/mcp"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	v1 "github.com/liujitcn/kratos-kube/backend/internal/service/manager/app/v1"
	"google.golang.org/grpc"
)

// Services 汇总当前业务应用端的服务实现。
type Services struct {
	ClusterInfo    *v1.ClusterInfoService
	ResourceInfo   *v1.ResourceInfoService
	ResourceEvent  *v1.ResourceEventService
	ResourceChange *v1.ResourceChangeService
	AlertRecord    *v1.AlertRecordService
	Issue          *v1.IssueService
	Metrics        *v1.MetricsService
}

// RegisterGRPC 注册当前业务应用端的 gRPC 服务。
func (s Services) RegisterGRPC(srv grpc.ServiceRegistrar) {
	appv1.RegisterClusterInfoServiceServer(srv, s.ClusterInfo)
	appv1.RegisterResourceInfoServiceServer(srv, s.ResourceInfo)
	appv1.RegisterResourceEventServiceServer(srv, s.ResourceEvent)
	appv1.RegisterResourceChangeServiceServer(srv, s.ResourceChange)
	appv1.RegisterAlertRecordServiceServer(srv, s.AlertRecord)
	appv1.RegisterIssueServiceServer(srv, s.Issue)
	appv1.RegisterMetricsServiceServer(srv, s.Metrics)
}

// RegisterHTTP 注册当前业务应用端的 HTTP 服务。
func (s Services) RegisterHTTP(srv *http.Server) {
	appv1.RegisterClusterInfoServiceHTTPServer(srv, s.ClusterInfo)
	appv1.RegisterResourceInfoServiceHTTPServer(srv, s.ResourceInfo)
	appv1.RegisterResourceEventServiceHTTPServer(srv, s.ResourceEvent)
	appv1.RegisterResourceChangeServiceHTTPServer(srv, s.ResourceChange)
	appv1.RegisterAlertRecordServiceHTTPServer(srv, s.AlertRecord)
	appv1.RegisterIssueServiceHTTPServer(srv, s.Issue)
	appv1.RegisterMetricsServiceHTTPServer(srv, s.Metrics)
}

// RegisterMCP 注册当前业务应用端的 MCP 工具。
func (s Services) RegisterMCP(mcpSrv *mcp.Server) {
	if mcpSrv == nil || mcpSrv.MCPServer() == nil {
		return
	}
	appv1.RegisterIssueServiceMCPTools(mcpSrv.MCPServer(), s.Issue)
}
