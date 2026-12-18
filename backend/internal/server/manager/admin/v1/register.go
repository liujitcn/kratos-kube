package v1

import (
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/liujitcn/kratos-kit/transport/mcp"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	v1 "github.com/liujitcn/kratos-kube/backend/internal/service/manager/admin/v1"
	"google.golang.org/grpc"
)

// Services 汇总当前业务管理端的服务实现。
type Services struct {
	ClusterCredential  *v1.ClusterCredentialService
	ClusterInfo        *v1.ClusterInfoService
	ClusterStatus      *v1.ClusterStatusService
	ClusterDataSource  *v1.ClusterDataSourceService
	ResourceCollection *v1.ResourceCollectionService
	ResourceInfo       *v1.ResourceInfoService
	ResourceEvent      *v1.ResourceEventService
	ResourceChange     *v1.ResourceChangeService
	AlertRule          *v1.AlertRuleService
	AlertRecord        *v1.AlertRecordService
	AlertAction        *v1.AlertActionService
	OperationRecord    *v1.OperationRecordService
	AssessmentTask     *v1.AssessmentTaskService
	AssessmentItem     *v1.AssessmentItemService
	Issue              *v1.IssueService
	Topology           *v1.TopologyService
	ClusterInsight     *v1.ClusterInsightService
	Metrics            *v1.MetricsService
	ClusterService     *v1.ClusterServiceService
}

// RegisterGRPC 注册当前业务管理端的 gRPC 服务。
func (s Services) RegisterGRPC(srv grpc.ServiceRegistrar) {
	adminv1.RegisterClusterCredentialServiceServer(srv, s.ClusterCredential)
	adminv1.RegisterClusterInfoServiceServer(srv, s.ClusterInfo)
	adminv1.RegisterClusterStatusServiceServer(srv, s.ClusterStatus)
	adminv1.RegisterClusterDataSourceServiceServer(srv, s.ClusterDataSource)
	adminv1.RegisterResourceCollectionServiceServer(srv, s.ResourceCollection)
	adminv1.RegisterResourceInfoServiceServer(srv, s.ResourceInfo)
	adminv1.RegisterResourceEventServiceServer(srv, s.ResourceEvent)
	adminv1.RegisterResourceChangeServiceServer(srv, s.ResourceChange)
	adminv1.RegisterAlertRuleServiceServer(srv, s.AlertRule)
	adminv1.RegisterAlertRecordServiceServer(srv, s.AlertRecord)
	adminv1.RegisterAlertActionServiceServer(srv, s.AlertAction)
	adminv1.RegisterOperationRecordServiceServer(srv, s.OperationRecord)
	adminv1.RegisterAssessmentTaskServiceServer(srv, s.AssessmentTask)
	adminv1.RegisterAssessmentItemServiceServer(srv, s.AssessmentItem)
	adminv1.RegisterIssueServiceServer(srv, s.Issue)
	adminv1.RegisterTopologyServiceServer(srv, s.Topology)
	adminv1.RegisterClusterInsightServiceServer(srv, s.ClusterInsight)
	adminv1.RegisterMetricsServiceServer(srv, s.Metrics)
	adminv1.RegisterClusterServiceServiceServer(srv, s.ClusterService)
}

// RegisterHTTP 注册当前业务管理端的 HTTP 服务。
func (s Services) RegisterHTTP(srv *http.Server) {
	adminv1.RegisterClusterCredentialServiceHTTPServer(srv, s.ClusterCredential)
	adminv1.RegisterClusterInfoServiceHTTPServer(srv, s.ClusterInfo)
	adminv1.RegisterClusterStatusServiceHTTPServer(srv, s.ClusterStatus)
	adminv1.RegisterClusterDataSourceServiceHTTPServer(srv, s.ClusterDataSource)
	adminv1.RegisterResourceCollectionServiceHTTPServer(srv, s.ResourceCollection)
	adminv1.RegisterResourceInfoServiceHTTPServer(srv, s.ResourceInfo)
	adminv1.RegisterResourceEventServiceHTTPServer(srv, s.ResourceEvent)
	adminv1.RegisterResourceChangeServiceHTTPServer(srv, s.ResourceChange)
	adminv1.RegisterAlertRuleServiceHTTPServer(srv, s.AlertRule)
	adminv1.RegisterAlertRecordServiceHTTPServer(srv, s.AlertRecord)
	adminv1.RegisterAlertActionServiceHTTPServer(srv, s.AlertAction)
	adminv1.RegisterOperationRecordServiceHTTPServer(srv, s.OperationRecord)
	adminv1.RegisterAssessmentTaskServiceHTTPServer(srv, s.AssessmentTask)
	adminv1.RegisterAssessmentItemServiceHTTPServer(srv, s.AssessmentItem)
	adminv1.RegisterIssueServiceHTTPServer(srv, s.Issue)
	adminv1.RegisterTopologyServiceHTTPServer(srv, s.Topology)
	adminv1.RegisterClusterInsightServiceHTTPServer(srv, s.ClusterInsight)
	adminv1.RegisterMetricsServiceHTTPServer(srv, s.Metrics)
	adminv1.RegisterClusterServiceServiceHTTPServer(srv, s.ClusterService)
}

// RegisterMCP 注册当前业务管理端的 MCP 工具。
func (s Services) RegisterMCP(mcpSrv *mcp.Server) {
	if mcpSrv == nil || mcpSrv.MCPServer() == nil {
		return
	}
	adminv1.RegisterIssueServiceMCPTools(mcpSrv.MCPServer(), s.Issue)
	adminv1.RegisterTopologyServiceMCPTools(mcpSrv.MCPServer(), s.Topology)
	adminv1.RegisterClusterInsightServiceMCPTools(mcpSrv.MCPServer(), s.ClusterInsight)
	adminv1.RegisterResourceInfoServiceOptionResourceNamespaceMCPTool(mcpSrv.MCPServer(), s.ResourceInfo)
	adminv1.RegisterResourceInfoServicePageResourceInfoMCPTool(mcpSrv.MCPServer(), s.ResourceInfo)
	adminv1.RegisterResourceInfoServiceGetResourceInfoMCPTool(mcpSrv.MCPServer(), s.ResourceInfo)
	adminv1.RegisterResourceInfoServiceGetNamespaceStatisticsMCPTool(mcpSrv.MCPServer(), s.ResourceInfo)
	adminv1.RegisterResourceEventServicePageResourceEventMCPTool(mcpSrv.MCPServer(), s.ResourceEvent)
	adminv1.RegisterResourceEventServiceGetResourceEventMCPTool(mcpSrv.MCPServer(), s.ResourceEvent)
	adminv1.RegisterResourceChangeServicePageResourceChangeMCPTool(mcpSrv.MCPServer(), s.ResourceChange)
	adminv1.RegisterResourceChangeServiceGetResourceChangeMCPTool(mcpSrv.MCPServer(), s.ResourceChange)
	adminv1.RegisterAlertRecordServicePageAlertRecordMCPTool(mcpSrv.MCPServer(), s.AlertRecord)
	adminv1.RegisterAlertRecordServiceGetAlertRecordMCPTool(mcpSrv.MCPServer(), s.AlertRecord)
	adminv1.RegisterAssessmentItemServicePageAssessmentItemMCPTool(mcpSrv.MCPServer(), s.AssessmentItem)
	adminv1.RegisterAssessmentItemServiceGetAssessmentItemMCPTool(mcpSrv.MCPServer(), s.AssessmentItem)
	adminv1.RegisterClusterStatusServicePageClusterStatusMCPTool(mcpSrv.MCPServer(), s.ClusterStatus)
	adminv1.RegisterClusterStatusServiceGetClusterStatusMCPTool(mcpSrv.MCPServer(), s.ClusterStatus)
	adminv1.RegisterResourceCollectionServicePageResourceCollectionMCPTool(mcpSrv.MCPServer(), s.ResourceCollection)
	adminv1.RegisterResourceCollectionServiceGetResourceCollectionMCPTool(mcpSrv.MCPServer(), s.ResourceCollection)
}
