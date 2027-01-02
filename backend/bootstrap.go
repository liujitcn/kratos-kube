package kratoskube

import (
	"github.com/google/wire"
	"github.com/liujitcn/kratos-admin/backend"
	"github.com/liujitcn/kratos-admin/backend/pkg/projectaccess"
	kratoscore "github.com/liujitcn/kratos-core"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/job"
	"github.com/liujitcn/kratos-core/module"
	"github.com/liujitcn/kratos-core/queue"
	"github.com/liujitcn/kratos-core/sse"
	"github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kit/transport/cron"
	projectModule "github.com/liujitcn/kratos-kube/backend/internal/module"
	"github.com/liujitcn/kratos-kube/backend/internal/stream"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
)

// ProviderSet 提供当前项目独立应用所需的 Core、Admin 和业务模块依赖。
var ProviderSet = wire.NewSet(
	kratoscore.ProviderSet,
	backend.ProviderSet,
	hostProviderSet,
)

// hostProviderSet 将当前项目业务模块与 Admin 的具名贡献合并为 Core 集合。
var hostProviderSet = wire.NewSet(
	projectaccess.NewLifecycle,
	stream.NewInsightEventBus,
	ProvideResources,
	ProvideProjectAssembly,
	ProvideModules,
	ProvideTasks,
	ProvideStreams,
	ProvideConsumers,
)

// ProvideResources 在业务模块内部创建项目资源，并合并 Admin 的静态资源。
func ProvideResources(adminResources backend.AdminResources) module.Resources {
	projectResources := projectModule.NewModuleResources()
	resources := make(module.Resources, 0, len(adminResources)+len(projectResources))
	resources = append(resources, module.Resources(adminResources)...)
	resources = append(resources, projectResources...)
	return resources
}

// ProvideProjectAssembly 为协议和定时任务共享项目装配，等待已受理的发布结束后清理资源。
func ProvideProjectAssembly(baseCase *biz.BaseCase, databases map[string]*gorm.Client) (projectModule.ProjectAssembly, func(), error) {
	assembly, cleanup, err := projectModule.BuildModules(baseCase, databases)
	if err != nil {
		return projectModule.ProjectAssembly{}, nil, err
	}
	return assembly, func() {
		assembly.WaitForReleases()
		cleanup()
	}, nil
}

// ProvideModules 合并业务和 Admin 协议模块，分别注册管理端和应用端助手工具。
func ProvideModules(adminModules backend.AdminModules, assembly projectModule.ProjectAssembly) (module.Modules, error) {
	err := adminModules.RegisterAIResponseBlockRule(backend.AIResponseBlockRule{
		ToolName: projectModule.InputFormToolName,
		Build:    projectModule.BuildInputFormResponseBlock,
	})
	if err != nil {
		return nil, err
	}
	err = adminModules.RegisterAgentTools("admin", assembly.AdminAgentTools...)
	if err != nil {
		return nil, err
	}
	err = adminModules.RegisterAgentTools("app", assembly.AppAgentTools...)
	if err != nil {
		return nil, err
	}
	modules := make(module.Modules, 0, len(adminModules)+len(assembly.Modules))
	modules = append(modules, module.Modules(adminModules)...)
	modules = append(modules, module.Modules(assembly.Modules)...)
	return modules, nil
}

// ProvideTasks 合并底座和业务定时任务。
func ProvideTasks(adminTasks backend.AdminTasks, databases map[string]*gorm.Client, eventBus *stream.InsightEventBus, assembly projectModule.ProjectAssembly) job.Tasks {
	return append(job.Tasks(adminTasks),
		&cron.Task{Name: task.MonitorTaskName, Exec: task.NewMonitorTaskWithEventBus(databases, eventBus)},
		&cron.Task{Name: task.CollectorTaskName, Exec: task.NewCollectorTaskWithEventBus(databases, eventBus)},
		&cron.Task{Name: task.UpgradeTaskName, Exec: assembly.UpgradeTask},
	)
}

// ProvideStreams 将 Admin SSE 流转换为 Core 流集合。
func ProvideStreams(adminStreams backend.AdminStreams) sse.Streams {
	streams := append(sse.Streams{}, sse.Streams(adminStreams)...)
	return append(streams, stream.NewResource())
}

// ProvideConsumers 将 Admin 队列消费者转换为 Core 消费者集合。
func ProvideConsumers(adminConsumers backend.AdminConsumers, eventBus *stream.InsightEventBus) queue.Consumers {
	consumers := append(queue.Consumers{}, queue.Consumers(adminConsumers)...)
	if eventBus != nil {
		consumers = append(consumers, eventBus.Consumer())
	}
	return consumers
}
