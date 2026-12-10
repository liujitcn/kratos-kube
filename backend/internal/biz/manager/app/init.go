package app

import (
	"github.com/google/wire"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
)

// ProviderSet 提供当前业务的 app 端依赖。
var ProviderSet = wire.NewSet(NewClusterInfoCase, NewResourceInfoCase, NewResourceEventCase, NewResourceChangeCase, NewAlertRecordCase, NewMetricsCase, task.NewMonitorTask)
