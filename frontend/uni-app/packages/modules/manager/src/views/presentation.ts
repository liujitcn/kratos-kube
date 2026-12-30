import type { MonitorOverview } from '../api/monitor'
import type { ClusterOverview } from '../rpc/manager/app/v1/cluster_info'
import type { MetricPoint, MetricTrend } from '../rpc/manager/app/v1/metrics'
import {
  alertKey,
  deliveryMethod,
  gib,
  healthKey,
  issueLifecycleKey,
  millicores,
  percent,
  resourceStatus,
} from './monitor'

export const trendKinds = [
  'Pod',
  'Deployment',
  'StatefulSet',
  'DaemonSet',
  'ReplicaSet',
  'Job',
  'CronJob',
]
export const kindOptions = [
  'Deployment',
  'StatefulSet',
  'DaemonSet',
  'Job',
  'CronJob',
  'Pod',
  'Node',
  'Namespace',
  'Service',
  'Ingress',
  'PersistentVolumeClaim',
  'ConfigMap',
  'Secret',
  'CustomResourceDefinition',
  'HorizontalPodAutoscaler',
]
export const alertViews = ['active_alerts', 'history_alerts', 'alerts']
export const alertSeverities = ['all_severities', 'info', 'warning', 'critical']
export const periods = [1, 6, 24]
export type Selector = {
  title: string
  labels: string[]
  index: number
  danger?: number
  select: (index: number) => void
}

/** 首页统计沿用集群授权范围，命名空间仅影响下面的记录。 */
export function homeStats(clusters: ClusterOverview[]) {
  const sum = (field: 'node_count' | 'pod_count' | 'active_alert_count') =>
    clusters.reduce((n, c) => n + Number(c[field] || 0), 0)
  return [
    { key: 'cluster_count', value: clusters.length, view: 'clusters' },
    { key: 'node_count', value: sum('node_count'), view: 'nodes' },
    { key: 'pod_count', value: sum('pod_count'), view: 'workloads' },
    { key: 'alert_count', value: sum('active_alert_count'), view: 'alerts' },
  ]
}

/** 统一展示本地观测时间，无法识别的时间保留原文。 */
export function displayTime(value: string, mode: 'short' | 'clock' | 'date' | 'full' = 'date') {
  if (!value) return '—'
  const date = new Date(value)
  if (!Number.isFinite(date.getTime())) return value
  const two = (n: number) => String(n).padStart(2, '0')
  const time = two(date.getHours()) + ':' + two(date.getMinutes())
  if (mode === 'short') return time
  const clock = time + ':' + two(date.getSeconds())
  if (mode === 'clock') return clock
  const day = two(date.getMonth() + 1) + '-' + two(date.getDate())
  return (mode === 'full' ? date.getFullYear() + '-' : '') + day + ' ' + clock
}

/** 以最近一次实际观测为准，不能用客户端刷新时间替代。 */
export function latestObservation(clusters: ClusterOverview[]) {
  return displayTime(
    clusters.reduce(
      (v, c) =>
        !Number.isFinite(Date.parse(v)) || Date.parse(c.observed_at) > Date.parse(v)
          ? c.observed_at
          : v,
      '',
    ),
    'clock',
  )
}

/** 以集群分组，保留接口返回的每条指标序列。 */
export function trendGroups(series: MetricTrend[]) {
  const groups = new Map<string, MetricTrend[]>()
  for (const row of series) {
    const group = groups.get(row.cluster_id)
    if (group) group.push(row)
    else groups.set(row.cluster_id, [row])
  }
  return Array.from(groups.values())
}

/** 时刻轴与折线共用采样时间区间；使用率超过 100% 时抬高上界。 */
export function chartScale(points: MetricPoint[]) {
  const max = Math.max(100, ...points.map((p) => Math.ceil(p.value / 20) * 20))
  const first = Date.parse(points[0]?.time),
    last = Date.parse(points[points.length - 1]?.time)
  const duration = last - first
  const ticks =
    duration > 0
      ? Array.from({ length: 5 }, (_, i) =>
          displayTime(new Date(first + (duration * i) / 4).toISOString(), 'short'),
        )
      : [displayTime(points[0]?.time, 'short')]
  return { max, ticks, first, duration }
}

/** 版本卡片与概况使用技术名称，管理页标题仍由语言包提供。 */
export function deliveryLabel(item: MonitorOverview, translate: (key: string) => string) {
  const method = deliveryMethod(item)
  return method === 'gitops' ? 'GitOps' : method === 'helm' ? 'Helm' : translate(method)
}

export function clusterDetailFields(cluster: ClusterOverview) {
  return [
    ['cluster_code', cluster.code || '—'],
    ['namespace_count', String(cluster.namespace_count ?? 0)],
    [
      'collection_sync',
      `${cluster.collection_synced_count ?? 0} / ${cluster.collection_total_count ?? 0}`,
    ],
  ]
}

/** 资源、事件、变更、告警、异常项和交付保留各自的原始字段。 */
export function detailFields(
  item: MonitorOverview,
  page: string,
  source: string,
  tab: string,
  translate: (key: string) => string,
) {
  return [
    ['name', item.resource_name || item.name],
    ['kind', item.kind],
    ['namespace', item.namespace],
    [
      'status',
      translate(
        page === 'issues'
          ? issueLifecycleKey(item.lifecycle_status)
          : page === 'alert'
            ? alertKey(item.status)
            : resourceStatus(source, item),
      ),
    ],
    [
      'severity',
      page === 'alert' || page === 'issues' ? translate(resourceStatus(source, item)) : '',
    ],
    ['health_status', page === 'change' ? translate(healthKey(item.health_status)) : ''],
    ['resource_uid', item.resource_uid],
    ['api_group', page === 'alert' ? item.api_group || 'core' : item.api_group],
    ['owner_uid', item.owner_uid],
    ['cpu_capacity', item.cpu_capacity_millicores ? millicores(item.cpu_capacity_millicores) : ''],
    ['memory_capacity', item.memory_capacity_bytes ? gib(item.memory_capacity_bytes) : ''],
    ['reason', item.reason],
    ['message', item.message],
    [
      'replicas',
      item.desired_replicas ? `${item.ready_replicas || '—'} / ${item.desired_replicas}` : '',
    ],
    ['available_replicas', item.available_replicas],
    ['updated_replicas', item.updated_replicas],
    ['restarts', item.restart_count],
    ['job_completions', item.job_completions],
    ['job_active', item.job_active],
    ['job_succeeded', item.job_succeeded],
    ['job_failed', item.job_failed],
    ['cron_schedule', item.cron_schedule],
    ['cron_suspended', item.cron_suspended],
    ['cron_active', item.cron_active],
    ['cron_last_schedule', item.cron_last_schedule],
    ['cron_last_success', item.cron_last_success],
    ['hpa_min_replicas', item.hpa_min_replicas],
    ['hpa_max_replicas', item.hpa_max_replicas],
    ['hpa_current_replicas', item.hpa_current_replicas],
    ['hpa_desired_replicas', item.hpa_desired_replicas],
    ['hpa_target_kind', item.hpa_target_kind],
    ['hpa_target_name', item.hpa_target_name],
    ['delivery_method', page === 'delivery' ? deliveryLabel(item, translate) : ''],
    [
      page === 'delivery' && deliveryMethod(item) === 'gitops' ? 'sync_status' : 'phase',
      item.phase,
    ],
    ['revision', item.revision],
    ['chart_name', item.chart_name],
    ['chart_version', item.chart_version],
    ['app_version', item.app_version],
    ['node', item.node_name],
    ['app', item.app_name],
    ...(item.kind === 'Node' && item.api_group === ''
      ? [
          [
            'ready',
            item.node_ready === 'true'
              ? translate('ready')
              : item.node_ready === 'false'
                ? translate('not_ready')
                : '—',
          ],
          [
            'schedulable',
            item.node_schedulable
              ? translate(item.node_schedulable === 'true' ? 'schedulable' : 'unschedulable')
              : '—',
          ],
          ['node_pod_capacity', `${item.node_pod_count || '—'} / ${item.node_pod_capacity || '—'}`],
          ['cpu', percent(item.cpu_usage_percent)],
          ['memory', percent(item.memory_usage_percent)],
          ['abnormal_conditions', item.node_abnormal_conditions],
        ]
      : []),
    ['event_count', item.event_count ? String(item.event_count) : ''],
    ['changed_fields', item.changed_fields],
    ['last_observed', item.observed_at ? displayTime(item.observed_at) : ''],
  ].filter(
    ([key, value]) =>
      value &&
      !(page === 'alert' && key === 'message') &&
      !(tab === 'diagnostics' && ['reason', 'message'].includes(key)),
  )
}

/** 显示日志级别，保留完整行文本、换行和可复制内容。 */
export function logSegments(text: string) {
  return text
    .split(/(^\d{2}:\d{2}:\d{2}(?=\s)|\b(?:INFO|WARN|WARNING|ERROR|FATAL|DEBUG)\b)/gm)
    .map((value, i) => ({
      value,
      tone:
        i % 2 === 0
          ? ''
          : value.includes(':')
            ? 'm-log-time'
            : value === 'WARN' || value === 'WARNING'
              ? 'm-log-warning'
              : value === 'ERROR' || value === 'FATAL'
                ? 'm-log-error'
                : 'm-log-info',
    }))
}

export type MonitorSkeletonLayout = 'home' | 'cluster' | 'metrics' | 'list'

/** 为主要监控入口选择贴合正文的骨架布局。 */
export function monitorSkeletonLayout(page: string): MonitorSkeletonLayout | undefined {
  if (page === 'home') return 'home'
  if (page === 'monitoring') return 'metrics'
  if (['clusters', 'cluster', 'capacity'].includes(page)) return 'cluster'
  if (['workloads', 'resources', 'alerts'].includes(page)) return 'list'
}
