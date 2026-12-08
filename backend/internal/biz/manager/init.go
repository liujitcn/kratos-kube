package manager

import (
	"github.com/google/wire"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/admin"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/app"
)

// ProviderSet 汇总当前业务的管理端与应用端依赖。
var ProviderSet = wire.NewSet(admin.ProviderSet, app.ProviderSet)
