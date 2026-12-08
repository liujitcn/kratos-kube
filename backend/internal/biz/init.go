package biz

import (
	"github.com/google/wire"
	business0 "github.com/liujitcn/kratos-kube/backend/internal/biz/manager"
)

// ProviderSet 汇总项目所有业务模块的 biz 层依赖。
var ProviderSet = wire.NewSet(business0.ProviderSet)
