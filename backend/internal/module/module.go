package module

import (
	coremodule "github.com/liujitcn/kratos-core/module"

	admin0 "github.com/liujitcn/kratos-kube/backend/internal/server/manager/admin/v1"
	app0 "github.com/liujitcn/kratos-kube/backend/internal/server/manager/app/v1"
)

// ProjectModules 表示当前项目提供给 Core 的协议模块集合。
type ProjectModules coremodule.Modules

// NewModules 创建当前项目提供给 Core 的具名模块集合。
func NewModules(

	admin0 *admin0.Services,
	app0 *app0.Services,

) ProjectModules {
	return ProjectModules{

		admin0, app0,
	}
}
