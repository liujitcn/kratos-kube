import type {
  ListResourceRequest,
  GetResourceRequest,
  ResourceOverview,
} from '../rpc/manager/app/v1/resource_info'
import type { ListAlertRequest, AlertOverview } from '../rpc/manager/app/v1/alert_record'
import type { IssueOverview, ListIssueRequest } from '../rpc/manager/app/v1/issue'
import { clusterInfoService } from './cluster-info'
import { resourceInfoService } from './resource-info'
import { resourceEventService } from './resource-event'
import { resourceChangeService } from './resource-change'
import { alertRecordService } from './alert-record'
import { metricsService } from './metrics'
import { issueService } from './issue'

export type MonitorQuery = ListResourceRequest &
  Pick<ListAlertRequest, 'severity'> &
  Pick<ListIssueRequest, 'lifecycle_status'>

/** 将不同业务记录映射到监控页面的展示结构。 */
export type MonitorOverview = ResourceOverview &
  Pick<AlertOverview, 'severity' | 'status' | 'resource_name' | 'resource_id'> & {
    event_count: number
    changed_fields: string
  }

/** 将各业务响应补齐为监控页面展示所需的默认值。 */
function toMonitorOverview(row: Partial<MonitorOverview>): MonitorOverview {
  return {
    id: '',
    cluster_id: '',
    cluster_name: '',
    namespace: '',
    kind: '',
    name: '',
    health_status: 0,
    reason: '',
    observed_at: '',
    resource_uid: '',
    message: '',
    desired_replicas: '',
    ready_replicas: '',
    restart_count: '',
    cpu_capacity_millicores: '',
    memory_capacity_bytes: '',
    phase: '',
    app_name: '',
    node_name: '',
    cpu_usage_percent: '',
    memory_usage_percent: '',
    owner_name: '',
    owner_kind: '',
    owner_uid: '',
    revision: '',
    version_history: '',
    api_group: '',
    node_ready: '',
    node_schedulable: '',
    node_pod_count: '',
    node_pod_capacity: '',
    node_abnormal_conditions: '',
    available_replicas: '',
    updated_replicas: '',
    job_completions: '',
    job_active: '',
    job_succeeded: '',
    job_failed: '',
    cron_schedule: '',
    cron_suspended: '',
    cron_active: '',
    cron_last_schedule: '',
    cron_last_success: '',
    hpa_min_replicas: '',
    hpa_max_replicas: '',
    hpa_current_replicas: '',
    hpa_desired_replicas: '',
    hpa_target_kind: '',
    hpa_target_name: '',
    drifted_resources: '',
    chart_name: '',
    chart_version: '',
    app_version: '',
    severity: 0,
    status: 0,
    event_count: 0,
    changed_fields: '',
    resource_name: '',
    resource_id: '',
    ...row,
  }
}

/** 将移动端 Issue 摘要映射为监控页面的只读展示结构。 */
function toIssueOverview(row: IssueOverview): MonitorOverview {
  return toMonitorOverview({
    id: row.id,
    cluster_id: row.cluster_id,
    cluster_name: row.cluster_name,
    namespace: row.namespace,
    kind: row.kind,
    name: row.name,
    severity: row.severity,
    reason: row.lifecycle_status,
    message: row.summary,
    observed_at: row.observed_at,
    health_status:
      row.lifecycle_status === 'active' ? 4 : row.lifecycle_status === 'recovered' ? 1 : 0,
  })
}

/** 根据页面视图调用各业务表专属接口。 */
export const monitorService = {
  ...clusterInfoService,
  ...metricsService,
  ReadPodLog: resourceInfoService.ReadPodLog,
  async ListResource(request: MonitorQuery) {
    const { view, related_uid, severity, ...filters } = request
    switch (view) {
      case 'events': {
        const result = await resourceEventService.ListEvent(filters)
        return {
          resources: (result.events ?? []).map(toMonitorOverview),
          total: result.total,
        }
      }
      case 'timeline': {
        const result = await resourceChangeService.ListChange(filters)
        return {
          resources: (result.changes ?? []).map(toMonitorOverview),
          total: result.total,
        }
      }
      case 'alerts':
      case 'history_alerts':
      case 'active_alerts': {
        const result = await alertRecordService.ListAlert({
          ...filters,
          view,
          severity,
        })
        return {
          resources: (result.alerts ?? []).map(toMonitorOverview),
          total: result.total,
        }
      }
      case 'issues': {
        const result = await issueService.ListIssue({
          cluster_id: filters.cluster_id,
          namespace: filters.namespace,
          kind: filters.kind,
          keyword: filters.keyword,
          lifecycle_status: request.lifecycle_status,
          page_num: filters.page_num,
          page_size: filters.page_size,
        })
        return {
          resources: (result.issues ?? []).map(toIssueOverview),
          total: result.total,
        }
      }
      default: {
        const result = await resourceInfoService.ListResource({
          ...filters,
          view,
          related_uid,
        })
        return {
          resources: (result.resources ?? []).map(toMonitorOverview),
          total: result.total,
        }
      }
    }
  },
  async GetResource(request: GetResourceRequest) {
    switch (request.view) {
      case 'events': {
        const result = await resourceEventService.GetEvent({ id: request.id })
        return {
          resource: result.event ? toMonitorOverview(result.event) : undefined,
        }
      }
      case 'timeline': {
        const result = await resourceChangeService.GetChange({
          id: request.id,
        })
        return {
          resource: result.change ? toMonitorOverview(result.change) : undefined,
        }
      }
      case 'alerts':
      case 'history_alerts':
      case 'active_alerts': {
        const result = await alertRecordService.GetAlert(request)
        return {
          resource: result.alert ? toMonitorOverview(result.alert) : undefined,
        }
      }
      case 'issues': {
        const result = await issueService.GetIssue({ id: request.id })
        return { resource: result ? toIssueOverview(result) : undefined }
      }
      default: {
        const result = await resourceInfoService.GetResource(request)
        return {
          resource: result.resource ? toMonitorOverview(result.resource) : undefined,
        }
      }
    }
  },
}
