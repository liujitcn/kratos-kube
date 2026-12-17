package datasource

import (
	"fmt"

	"github.com/liujitcn/kube-kit/cost"
)

// NamespaceCosts 按配置的集群范围和命名空间归集 OpenCost 成本。
func NamespaceCosts(source Source, items []cost.Allocation, namespace string) ([]cost.Row, error) {
	scope := cost.Scope{Namespace: namespace}
	switch source.ClusterScopeType {
	case 1:
		// 专用端点应仅包含单个集群，否则拒绝将多集群成本归入同一集群。
		clusters := map[string]struct{}{}
		for _, item := range items {
			clusters[item.Cluster] = struct{}{}
		}
		if len(clusters) > 1 {
			return nil, fmt.Errorf("专用成本数据源返回多个集群，请配置共享数据源")
		}
	case 2:
		if source.ClusterLabel != "cluster" || source.ClusterLabelValue == "" {
			// OpenCost 为专有名词，且该文案是 i18n legacy key 源文，改首字母会破坏翻译键。
			return nil, fmt.Errorf("OpenCost 共享数据源需要 cluster 标签") //nolint:staticcheck // ST1005: 专有名词大写
		}
		scope.Cluster = source.ClusterLabelValue
	default:
		return nil, fmt.Errorf("数据源范围无效")
	}
	for i := range items {
		items[i].Workload = ""
		items[i].WorkloadKind = ""
	}
	return cost.Aggregate(items, scope)
}
