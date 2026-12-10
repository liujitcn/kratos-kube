package v1

import (
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/liujitcn/kratos-kit/transport/mcp"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	service "github.com/liujitcn/kratos-kube/backend/internal/service/manager/app/v1"
	"google.golang.org/grpc"
)

// Services 汇总当前业务应用端的服务实现。
type Services struct {
	ClusterInfo    *service.ClusterInfoService
	ResourceInfo   *service.ResourceInfoService
	ResourceEvent  *service.ResourceEventService
	ResourceChange *service.ResourceChangeService
	AlertRecord    *service.AlertRecordService
	Metrics        *service.MetricsService
}

// RegisterGRPC 注册当前业务应用端的 gRPC 服务。
func (s Services) RegisterGRPC(srv grpc.ServiceRegistrar) {
	appv1.RegisterClusterInfoServiceServer(srv, s.ClusterInfo)
	appv1.RegisterResourceInfoServiceServer(srv, s.ResourceInfo)
	appv1.RegisterResourceEventServiceServer(srv, s.ResourceEvent)
	appv1.RegisterResourceChangeServiceServer(srv, s.ResourceChange)
	appv1.RegisterAlertRecordServiceServer(srv, s.AlertRecord)
	appv1.RegisterMetricsServiceServer(srv, s.Metrics)
}

// RegisterHTTP 注册当前业务应用端的 HTTP 服务。
func (s Services) RegisterHTTP(srv *http.Server) {
	appv1.RegisterClusterInfoServiceHTTPServer(srv, s.ClusterInfo)
	appv1.RegisterResourceInfoServiceHTTPServer(srv, s.ResourceInfo)
	appv1.RegisterResourceEventServiceHTTPServer(srv, s.ResourceEvent)
	appv1.RegisterResourceChangeServiceHTTPServer(srv, s.ResourceChange)
	appv1.RegisterAlertRecordServiceHTTPServer(srv, s.AlertRecord)
	appv1.RegisterMetricsServiceHTTPServer(srv, s.Metrics)
}

// RegisterMCP 注册当前业务应用端的 MCP 工具。
func (s Services) RegisterMCP(mcpSrv *mcp.Server) {}
