package admin

import (
	"github.com/google/wire"
	v1 "github.com/liujitcn/kratos-kube/backend/internal/server/manager/admin/v1"
)

// ProviderSet 汇总当前业务的 admin 端版本依赖。
var ProviderSet = wire.NewSet(v1.ProviderSet)
