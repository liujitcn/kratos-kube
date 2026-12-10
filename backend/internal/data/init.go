package data

import (
	"github.com/google/wire"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
)

// ProviderSet 提供当前项目的数据访问依赖。
var ProviderSet = wire.NewSet(gendata.ProviderSet, wire.Bind(new(gendata.QueryProvider), new(*gendata.Data)), NewPlatformReferences)

// Models 汇总当前项目的数据库模型，用于启动时自动迁移表结构。
func Models() []any {
	return gendata.Models()
}
