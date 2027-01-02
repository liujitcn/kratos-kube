package main

import base "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"

const (
	adminPrefix      = "manager_admin_v1_"
	appPrefix        = "manager_app_v1_"
	biPrefix         = "bi_admin_v1_bi_query_service_"
	shortcutBoundary = "只用当前授权的只读查询。缺少问数数据源时用获准的业务接口，无法完整统计时明确说明。注明范围、时间和采集缺口，不推测数值。"
)

type shortcut struct {
	terminal                        base.Terminal
	key, group, title, tool, prompt string
	sort                            int32
}

var shortcuts = []shortcut{
	{adminTerminal, "kube_admin_project_health", "智能问数", "各项目集群健康", biPrefix + "list_bi_sources", "按项目名称统计当前启用集群数和已采集集群的健康状态分布，列出未采集数量。优先用 kube_clusters 和 kube_health，缺源时查集群概况并注明可用范围。", 110},
	{adminTerminal, "kube_admin_resource_rank", "智能问数", "异常资源分布", biPrefix + "list_bi_sources", "用 kube_resources 按集群名称、命名空间统计当前降级、异常、缺失的在用资源数，降序列出前十并注明筛选条件。", 120},
	{adminTerminal, "kube_admin_alert_trend", "智能问数", "近七天告警趋势", biPrefix + "list_bi_sources", "按北京时间含今天近七个自然日，用 kube_alerts 按首次触发日期和严重程度统计已触发告警记录数。区分新增和当前活动，标明今天尚未结束。", 130},
	{adminTerminal, "kube_admin_open_issues", "智能问数", "待处理异常排行", biPrefix + "list_bi_sources", "用 kube_issues 按项目名称、集群名称统计当前活动且待处理的异常项数量，降序列出前十。按异常项计数，另列严重项数，不要累加重复发生次数。", 140},
	{adminTerminal, "kube_admin_events", "智能问数", "高频警告原因", biPrefix + "list_bi_sources", "用 kube_events 查询最近24小时内最后发生的警告事件，按原因和集群统计事件记录数，列出前五。把累计重复次数单独说明。", 150},
	{adminTerminal, "kube_admin_changes", "智能问数", "今日资源变更", biPrefix + "list_bi_sources", "用 kube_changes 按北京时间今天的观测时间统计各集群资源创建、更新、删除记录数，排除首次观测，标出配置变更集中的命名空间。", 160},
	{adminTerminal, "kube_admin_apps", "智能问数", "各项目应用规模", biPrefix + "list_bi_sources", "用 kube_applications 按项目名称和启用状态统计未删除的应用定义数量，按数量降序展示，区分应用定义和发布次数。", 170},
	{adminTerminal, "kube_admin_capacity", "集群运维", "容量调整建议", adminPrefix + "cluster_status_service_get_capacity_recommendations", "先确认目标集群，再查询容量建议。按工作负载对比当前和建议的 CPU、内存请求量，说明采样时间和风险，仅给出建议。", 210},
	{adminTerminal, "kube_admin_collector", "集群运维", "采集缺口排查", adminPrefix + "resource_collection_service_page_resource_collection", "检查资源采集状态，按集群列出中断、权限不足、不可用的资源类型和最近同步时间，给出核查顺序。", 220},
	{adminTerminal, "kube_admin_drift", "集群运维", "交付漂移检查", adminPrefix + "cluster_insight_service_page_delivery_drift", "查询交付漂移，列出期望版本、实际版本、最近观测和覆盖情况，区分已解决和待核查的记录。", 230},
	{appTerminal, "kube_app_health", "智能问数", "集群健康概况", appPrefix + "cluster_info_service_list_cluster", "查询授权集群概况，统计各连接和健康状态的集群数，列出异常集群及最近采集时间，未知单列。", 110},
	{appTerminal, "kube_app_nodes", "智能问数", "节点就绪率", appPrefix + "cluster_info_service_list_cluster", "逐集群列出就绪节点数、总节点数、就绪率和 Pod 数，优先显示就绪率低的集群。节点总数为零时不计算比例。", 120},
	{appTerminal, "kube_app_alerts", "智能问数", "当前活动告警", appPrefix + "alert_record_service_list_alert", "用 active_alerts 查询当前活动告警总数，再按严重程度筛选统计各级 total，列出需优先核查的资源和时间。", 130},
	{appTerminal, "kube_app_issues", "智能问数", "活动异常项", appPrefix + "issue_service_list_issue", "查询 lifecycle_status=active 的异常项，报告总数，按严重程度列出本页的集群、资源、诊断摘要和观测时间。不推断处理状态。", 140},
	{appTerminal, "kube_app_resources", "智能问数", "异常资源统计", appPrefix + "resource_info_service_list_resource", "用 view=issues 查询当前异常资源总数，列出本页的集群、命名空间、资源和健康原因。区分资源和异常项。", 150},
	{appTerminal, "kube_app_workloads", "智能问数", "工作负载规模", appPrefix + "resource_info_service_list_resource", "用 view=workloads 查询工作负载总数。需要按集群比较时逐集群查询 total，无法覆盖全部集群须说明。", 160},
	{appTerminal, "kube_app_sources", "智能问数", "可用问数数据源", biPrefix + "list_bi_sources", "列出我有权限查看的 Kubernetes 问数数据源、指标和时间字段，按源给出示例问题。只介绍目录，不调用管理端聚合或写入工具。", 170},
	{appTerminal, "kube_app_metrics", "监控排查", "近六小时用量", appPrefix + "metrics_service_get_metric_trend", "查询近6小时 CPU 和内存趋势，按集群及指标列出有采样的最新值、峰值和峰值时间，不将采样空缺计作零。", 210},
	{appTerminal, "kube_app_events", "监控排查", "近期警告事件", appPrefix + "resource_event_service_list_event", "查看最近20条资源事件，列出其中的警告、对象、原因和最后发生时间。限定在这批记录内，累计次数单列。", 220},
	{appTerminal, "kube_app_changes", "监控排查", "最近资源变更", appPrefix + "resource_change_service_list_change", "查看最近20条资源变更，按观测时间列出对象和变更类型，将首次观测与实际增删改分开，避免推断故障原因。", 230},
}
