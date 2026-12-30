package module

import (
	"github.com/liujitcn/kratos-admin/backend/pkg/agent"
	"github.com/liujitcn/kratos-core/module"
	adminapi "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
	v1 "github.com/liujitcn/kratos-kube/backend/internal/server/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-kube/backend/internal/server/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
)

// ProjectModules 表示当前项目提供给 Core 的协议模块集合。
type ProjectModules module.Modules

// ProjectAssembly 表示当前项目的协议模块、助手工具和发布任务。
type ProjectAssembly struct {
	Modules         ProjectModules
	AgentTools      []agent.Tool
	UpgradeTask     task.UpgradeTask
	WaitForReleases func()
}

// NewModules 装配协议模块、助手工具和应用发布生命周期。
func NewModules(
	adminServices *v1.Services,
	appServices *appv1.Services,
	applications *admin.ClusterServiceCase,
) (ProjectAssembly, error) {
	tools := make([]agent.Tool, 0, 45)
	var item agent.Tool
	var err error
	item, err = adminapi.NewClusterInfoServiceOptionClusterInfoAgentTool(adminServices.ClusterInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterInfoServiceListClusterOverviewAgentTool(adminServices.ClusterInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterInfoServicePageClusterInfoAgentTool(adminServices.ClusterInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterInfoServiceGetClusterInfoAgentTool(adminServices.ClusterInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterStatusServicePageClusterStatusAgentTool(adminServices.ClusterStatus)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterStatusServiceGetClusterStatusAgentTool(adminServices.ClusterStatus)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterStatusServiceGetCapacityRecommendationsAgentTool(adminServices.ClusterStatus)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceInfoServiceOptionResourceNamespaceAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceInfoServicePageResourceInfoAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceInfoServiceGetResourceInfoAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceInfoServiceGetNamespaceStatisticsAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceInfoServiceReadResourceManifestAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceInfoServiceCompareResourcesAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceInfoServiceReadPodLogAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceEventServicePageResourceEventAgentTool(adminServices.ResourceEvent)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceEventServiceGetResourceEventAgentTool(adminServices.ResourceEvent)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceChangeServicePageResourceChangeAgentTool(adminServices.ResourceChange)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceChangeServiceGetResourceChangeAgentTool(adminServices.ResourceChange)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterInsightServicePageTrafficEdgeAgentTool(adminServices.ClusterInsight)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterInsightServicePageVulnerabilityAgentTool(adminServices.ClusterInsight)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterInsightServicePageDeliveryDriftAgentTool(adminServices.ClusterInsight)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewTopologyServiceGetTopologyAgentTool(adminServices.Topology)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewMetricsServiceGetMetricTrendAgentTool(adminServices.Metrics)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewAlertRecordServicePageAlertRecordAgentTool(adminServices.AlertRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewAlertRecordServiceGetAlertRecordAgentTool(adminServices.AlertRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewIssueServicePageIssueAgentTool(adminServices.Issue)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewIssueServiceGetIssueAgentTool(adminServices.Issue)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewIssueServiceGetIssueContextAgentTool(adminServices.Issue)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceCollectionServicePageResourceCollectionAgentTool(adminServices.ResourceCollection)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewResourceCollectionServiceGetResourceCollectionAgentTool(adminServices.ResourceCollection)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewOperationRecordServicePageOperationRecordAgentTool(adminServices.OperationRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewOperationRecordServiceGetOperationRecordAgentTool(adminServices.OperationRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewOperationRecordServiceRunWorkloadOperationAgentTool(adminServices.OperationRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServicePageClusterServiceAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServiceListClusterServiceReleasesAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServiceGetClusterServiceAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServiceSaveClusterServiceAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServicePreviewClusterServiceManifestAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServiceSaveClusterServiceVersionAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServiceCompareClusterServiceVersionAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServiceGetClusterServiceVersionAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServicePublishClusterServiceVersionAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServicePreviewClusterServiceReleaseAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminapi.NewClusterServiceServiceRunClusterServiceReleaseAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = NewInputFormTool()
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	return ProjectAssembly{Modules: ProjectModules{adminServices, appServices}, AgentTools: tools, UpgradeTask: applications.RunDueUpgrades, WaitForReleases: applications.WaitForReleases}, nil
}
