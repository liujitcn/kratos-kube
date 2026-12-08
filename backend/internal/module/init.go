package module

import (
	"github.com/google/wire"
	"github.com/liujitcn/kratos-kube/backend/internal/biz"
	"github.com/liujitcn/kratos-kube/backend/internal/config"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kratos-kube/backend/internal/server"
	"github.com/liujitcn/kratos-kube/backend/internal/service"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
)

// ProviderSet 装配当前项目业务依赖与协议模块。
var ProviderSet = wire.NewSet(biz.ProviderSet, config.ProviderSet, data.ProviderSet, server.ProviderSet, service.ProviderSet, task.ProviderSet, NewModules)
