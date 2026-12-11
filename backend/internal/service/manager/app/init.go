package app

import (
	"github.com/google/wire"
	v1 "github.com/liujitcn/kratos-kube/backend/internal/service/manager/app/v1"
)

// ProviderSet 汇总当前业务的 app 端版本依赖。
var ProviderSet = wire.NewSet(v1.ProviderSet)
