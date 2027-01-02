package module

import (
	"github.com/liujitcn/kratos-admin/backend/pkg/agent"
	"github.com/liujitcn/kratos-core/module"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
	v1 "github.com/liujitcn/kratos-kube/backend/internal/server/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-kube/backend/internal/server/manager/app/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
)

// ProjectModules 表示当前项目提供给 Core 的协议模块集合。
type ProjectModules module.Modules

// ProjectAssembly 表示当前项目的协议模块、助手工具和发布任务。
type ProjectAssembly struct {
	Modules ProjectModules
	// AdminAgentTools 包含管理端查询和需要确认的运维工具。
	AdminAgentTools []agent.Tool
	// AppAgentTools 仅包含移动端已授权的监控查询。
	AppAgentTools   []agent.Tool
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
	item, err = adminv1.NewClusterInfoServiceOptionClusterInfoAgentTool(adminServices.ClusterInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterInfoServiceListClusterOverviewAgentTool(adminServices.ClusterInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterInfoServicePageClusterInfoAgentTool(adminServices.ClusterInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterInfoServiceGetClusterInfoAgentTool(adminServices.ClusterInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterStatusServicePageClusterStatusAgentTool(adminServices.ClusterStatus)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterStatusServiceGetClusterStatusAgentTool(adminServices.ClusterStatus)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterStatusServiceGetCapacityRecommendationsAgentTool(adminServices.ClusterStatus)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceInfoServiceOptionResourceNamespaceAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceInfoServicePageResourceInfoAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceInfoServiceGetResourceInfoAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceInfoServiceGetNamespaceStatisticsAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceInfoServiceReadResourceManifestAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceInfoServiceCompareResourcesAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceInfoServiceReadPodLogAgentTool(adminServices.ResourceInfo)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceEventServicePageResourceEventAgentTool(adminServices.ResourceEvent)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceEventServiceGetResourceEventAgentTool(adminServices.ResourceEvent)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceChangeServicePageResourceChangeAgentTool(adminServices.ResourceChange)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceChangeServiceGetResourceChangeAgentTool(adminServices.ResourceChange)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterInsightServicePageTrafficEdgeAgentTool(adminServices.ClusterInsight)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterInsightServicePageVulnerabilityAgentTool(adminServices.ClusterInsight)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterInsightServicePageDeliveryDriftAgentTool(adminServices.ClusterInsight)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewTopologyServiceGetTopologyAgentTool(adminServices.Topology)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewMetricsServiceGetMetricTrendAgentTool(adminServices.Metrics)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewAlertRecordServicePageAlertRecordAgentTool(adminServices.AlertRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewAlertRecordServiceGetAlertRecordAgentTool(adminServices.AlertRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewIssueServicePageIssueAgentTool(adminServices.Issue)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewIssueServiceGetIssueAgentTool(adminServices.Issue)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewIssueServiceGetIssueContextAgentTool(adminServices.Issue)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceCollectionServicePageResourceCollectionAgentTool(adminServices.ResourceCollection)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewResourceCollectionServiceGetResourceCollectionAgentTool(adminServices.ResourceCollection)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewOperationRecordServicePageOperationRecordAgentTool(adminServices.OperationRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewOperationRecordServiceGetOperationRecordAgentTool(adminServices.OperationRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewOperationRecordServiceRunWorkloadOperationAgentTool(adminServices.OperationRecord)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServicePageClusterServiceAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServiceListClusterServiceReleasesAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServiceGetClusterServiceAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServiceSaveClusterServiceAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServicePreviewClusterServiceManifestAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServiceSaveClusterServiceVersionAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServiceCompareClusterServiceVersionAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServiceGetClusterServiceVersionAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServicePublishClusterServiceVersionAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServicePreviewClusterServiceReleaseAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = adminv1.NewClusterServiceServiceRunClusterServiceReleaseAgentTool(adminServices.ClusterService)
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	item, err = NewInputFormTool()
	if err != nil {
		return ProjectAssembly{}, err
	}
	tools = append(tools, item)
	var appTools []agent.Tool
	appTools, err = appServices.AppAgentTools()
	if err != nil {
		return ProjectAssembly{}, err
	}
	return ProjectAssembly{
		Modules:         ProjectModules{adminServices, appServices},
		AdminAgentTools: tools,
		AppAgentTools:   appTools,
		UpgradeTask:     applications.RunDueUpgrades,
		WaitForReleases: applications.WaitForReleases,
	}, nil
}
