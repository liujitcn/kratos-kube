package stream

import (
	"fmt"

	"github.com/liujitcn/kratos-kit/transport/sse"
)

const (
	// ResourceStreamID 是 集群洞察 资源变更失效通知流标识。
	ResourceStreamID = "cluster.insight.resource"
	// ResourceChangedEvent 是资源投影发生变化时发送的事件标识。
	ResourceChangedEvent = "cluster.insight.resource.changed"
	// ResourceResyncedEvent 是资源版本过期后完成全量重同步时发送的事件标识。
	ResourceResyncedEvent = "cluster.insight.resource.resynced"
)

var _ sse.SSEStream = (*Resource)(nil)

// Resource 描述按租户隔离的 集群洞察 资源只读刷新流。
//
// 流只发送“需要重新查询”的失效通知，不携带资源名称、UID、事件消息或
// 项目数据。客户端收到通知后必须重新调用带权限过滤的查询接口，因此不会
// 因租户内用户的项目权限差异而泄露资源明细。
type Resource struct{}

// NewResource 创建 集群洞察 资源刷新流定义。
func NewResource() *Resource {
	return &Resource{}
}

// ID 返回 集群洞察 资源刷新流标识。
func (*Resource) ID() string {
	return ResourceStreamID
}

// Resolve 将旧版无租户请求映射到用户隔离的兼容流标识。
func (*Resource) Resolve(_ string, userID int64) (string, error) {
	if userID <= 0 {
		return "", fmt.Errorf("用户标识无效")
	}
	return fmt.Sprintf("%s:user:%d", ResourceStreamID, userID), nil
}

// ResolveTenant 将经过 Core 认证的请求映射到租户隔离流。
func (*Resource) ResolveTenant(_ string, userID, tenantID int64) (string, error) {
	if userID <= 0 || tenantID <= 0 {
		return "", fmt.Errorf("用户或租户标识无效")
	}
	return fmt.Sprintf("%s:tenant:%d", ResourceStreamID, tenantID), nil
}
