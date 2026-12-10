package v1

import (
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/liujitcn/kratos-kit/transport/mcp"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	service "github.com/liujitcn/kratos-kube/backend/internal/service/manager/admin/v1"
	"google.golang.org/grpc"
)

// Services 汇总当前业务管理端的服务实现。
type Services struct {
	ClusterCredential  *service.ClusterCredentialService
	ClusterInfo        *service.ClusterInfoService
	ClusterStatus      *service.ClusterStatusService
	ClusterDataSource  *service.ClusterDataSourceService
	ResourceCollection *service.ResourceCollectionService
	ResourceInfo       *service.ResourceInfoService
	ResourceEvent      *service.ResourceEventService
	ResourceChange     *service.ResourceChangeService
	AlertRule          *service.AlertRuleService
	AlertRecord        *service.AlertRecordService
	AlertAction        *service.AlertActionService
	OperationRecord    *service.OperationRecordService
	AssessmentTask     *service.AssessmentTaskService
	AssessmentItem     *service.AssessmentItemService
	Metrics            *service.MetricsService
	ClusterService     *service.ClusterServiceService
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
	adminv1.RegisterMetricsServiceHTTPServer(srv, s.Metrics)
	adminv1.RegisterClusterServiceServiceHTTPServer(srv, s.ClusterService)
}

// RegisterMCP 注册当前业务管理端的 MCP 工具。
func (s Services) RegisterMCP(mcpSrv *mcp.Server) {}
