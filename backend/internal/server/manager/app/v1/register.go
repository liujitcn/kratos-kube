package v1

import (
	"github.com/cloudwego/eino/components/tool"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/liujitcn/kratos-kit/transport/mcp"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	v1 "github.com/liujitcn/kratos-kube/backend/internal/service/manager/app/v1"
	"google.golang.org/grpc"
)

// Services 汇总当前业务应用端的服务实现。
type Services struct {
	// Platform 提供底座菜单与字典的只读翻译查询。
	Platform       *data.PlatformReferences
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
	if server, ok := srv.(*kratosgrpc.Server); ok {
		s.registerLocalization(server.Use)
	}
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
	s.registerLocalization(srv.Use)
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

// AppAgentTools 为 uni-app 和 Taro 装配授权监控查询。原始容器日志仅供用户在详情页查看。
func (s Services) AppAgentTools() ([]tool.BaseTool, error) {
	factories := []func() (tool.InvokableTool, error){
		func() (tool.InvokableTool, error) {
			return appv1.NewClusterInfoServiceListClusterAgentTool(s.ClusterInfo)
		},
		func() (tool.InvokableTool, error) {
			return appv1.NewResourceInfoServiceListResourceAgentTool(s.ResourceInfo)
		},
		func() (tool.InvokableTool, error) {
			return appv1.NewResourceInfoServiceGetResourceAgentTool(s.ResourceInfo)
		},
		func() (tool.InvokableTool, error) {
			return appv1.NewResourceEventServiceListEventAgentTool(s.ResourceEvent)
		},
		func() (tool.InvokableTool, error) {
			return appv1.NewResourceEventServiceGetEventAgentTool(s.ResourceEvent)
		},
		func() (tool.InvokableTool, error) {
			return appv1.NewResourceChangeServiceListChangeAgentTool(s.ResourceChange)
		},
		func() (tool.InvokableTool, error) {
			return appv1.NewResourceChangeServiceGetChangeAgentTool(s.ResourceChange)
		},
		func() (tool.InvokableTool, error) {
			return appv1.NewAlertRecordServiceListAlertAgentTool(s.AlertRecord)
		},
		func() (tool.InvokableTool, error) { return appv1.NewAlertRecordServiceGetAlertAgentTool(s.AlertRecord) },
		func() (tool.InvokableTool, error) { return appv1.NewIssueServiceListIssueAgentTool(s.Issue) },
		func() (tool.InvokableTool, error) { return appv1.NewIssueServiceGetIssueAgentTool(s.Issue) },
		func() (tool.InvokableTool, error) { return appv1.NewMetricsServiceGetMetricTrendAgentTool(s.Metrics) },
	}
	tools := make([]tool.BaseTool, 0, len(factories))
	for _, create := range factories {
		item, err := create()
		if err != nil {
			return nil, err
		}
		tools = append(tools, item)
	}
	return tools, nil
}
