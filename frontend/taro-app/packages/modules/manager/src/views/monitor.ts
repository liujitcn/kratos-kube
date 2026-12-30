import { getCurrentLocale } from "@liujitcn/kratos-taro-app-core";
import type { MonitorOverview as ResourceOverview, MonitorQuery as ListResourceRequest } from "../api/monitor";

/** 按当前语言格式化数值（千分位与小数分隔符随 locale 变化）。 */
function formatNumber(value: number, minimumFractionDigits = 1): string {
  try {
    return new Intl.NumberFormat(getCurrentLocale(), { minimumFractionDigits, maximumFractionDigits: 1 }).format(value);
  } catch {
    return String(Number.isInteger(value) && !minimumFractionDigits ? value : value.toFixed(1));
  }
}

export const homeViews = [
  "monitoring",
  "issues",
  "nodes",
  "workloads",
  "resources",
  "events",
  "timeline",
  "capacity",
];
export const quickViews = [
  "monitoring",
  "issues",
  "nodes",
  "workloads",
  "namespaces",
  "resources",
  "capacity",
  "topology",
  "events",
  "timeline",
  "alerts",
  "release",
];
export const detailViews = ["detail", "event", "change", "alert", "delivery"];
export const resourceTabs = [
  "overview",
  "pods",
  "metrics",
  "logs",
  "events",
  "topology",
  "related",
  "timeline",
  "diagnostics",
];
const health = [
  "unknown",
  "healthy",
  "progressing",
  "degraded",
  "unhealthy",
  "suspended",
  "missing",
  "unknown",
];
const connection = [
  "unknown",
  "unknown",
  "online",
  "offline",
  "auth_failed",
  "permission_denied",
];
const severity = ["unknown", "info", "warning", "critical"];
const event = ["unknown", "normal", "warning", "other"];
const change = ["unknown", "created", "updated", "deleted", "observed"];
const alert = ["unknown", "pending", "firing", "resolved", "terminated"];

export function labelKey(key: string): string {
  return `kube.${key}`;
}
/** 按模块实际注册的名称跳转，异常项和交付详情没有 KUBE 前缀。 */
export function viewKey(page: string): string {
  return ['home', 'issues', 'delivery'].includes(page) ? page.toUpperCase() : `KUBE_${page.toUpperCase()}`
}
export function healthKey(status: number): string {
  return health[status] || "unknown";
}
export function connectionKey(status: number): string {
  return connection[status] || "unknown";
}
export function alertKey(status: number): string {
  return alert[status] || "unknown";
}
export function resourceStatus(
  view: string,
  resource: ResourceOverview,
): string {
  if (["alerts", "active_alerts", "history_alerts", "issues"].includes(view))
    return severity[resource.severity] || "unknown";
  if (view === "events") return event[resource.status] || "unknown";
  if (view === "timeline") return change[resource.status] || "unknown";
  return healthKey(resource.health_status);
}
export const relationshipTabs = ["pods", "topology", "related", "logs"];
export const listTabs = ["events", "timeline", ...relationshipTabs];

export function detailView(view: string): string {
  if (view === "issues") return "issues";
  if (view === "events") return "event";
  if (view === "timeline") return "change";
  if (["alerts", "active_alerts", "history_alerts"].includes(view))
    return "alert";
  if (view === "release" || view === "helm" || view === "gitops")
    return "delivery";
  return "detail";
}
export const kindFilterViews = ['resources', 'workloads', 'events', 'timeline', 'alerts', 'issues']
export const issueLifecycles = ['active', 'recovered', 'unknown']

export function issueLifecycleKey(value: string): string {
  return value === 'active' || value === 'recovered' ? 'issue_' + value : 'unknown'
}

/** 异常项列表与详情共用已授权的 ISSUES 菜单。 */
export function isDetailPage(page: string, id: string): boolean {
  return detailViews.includes(page) || (page === 'issues' && !!id)
}

/** 详情接口由页面所属菜单决定，保留同一服务内的资源视图。 */
export function detailSource(page: string, view: string): string {
  if (page === 'detail') {
    return ['workloads', 'topology', 'nodes', 'namespaces'].includes(view) ? view : 'resources'
  }
  if (view && detailView(view) === page) return view
  if (page === 'event') return 'events'
  if (page === 'change') return 'timeline'
  if (page === 'alert') return 'alerts'
  if (page === 'delivery') return 'release'
  return page === 'issues' ? 'issues' : 'resources'
}

/** 通过集群和 Kubernetes UID 查询同一个对象的观测数据。 */
export function resourceScope(item: ResourceOverview): Record<string, string> {
  return { cluster_id: item.cluster_id, namespace: item.namespace, resource_uid: item.resource_uid }
}

export function query(
  view: string,
  cluster_id = "",
  namespace = "",
  kind = "",
  keyword = "",
  page_num = 1,
  resource_uid = "",
  related_uid = "",
): ListResourceRequest {
  return {
    view,
    cluster_id,
    namespace,
    kind,
    keyword,
    page_num,
    page_size: 20,
    resource_uid,
    related_uid,
  };
}
/** 按当前语言展示集群 CPU 容量，保留毫核单位。 */
export function millicores(value: string): string {
  return value && Number.isFinite(Number(value)) ? formatNumber(Number(value), 0) : '—'
}
export function gib(bytes: string): string {
  return bytes && Number.isFinite(Number(bytes))
    ? formatNumber(Number(bytes) / 1073741824, 0)
    : "—";
}
export function percent(value: string): string {
  return value && Number.isFinite(Number(value))
    ? `${formatNumber(Number(value))}%`
    : "—";
}
export function width(value: string): string {
  const number = Number(value);
  return `${value && Number.isFinite(number) ? Math.max(0, Math.min(number, 100)) : 0}%`;
}

export function versionHistory(
  value: string,
): { version: string; status: string; created_at: string }[] {
  if (!value) return [];
  try {
    const records = JSON.parse(value);
    return Array.isArray(records) ? records : [];
  } catch {
    return [];
  }
}

/** 根据资源实际 API 组识别应用交付方式。 */
export function deliveryMethod(resource: ResourceOverview): string {
  if (resource.api_group === "helm.storage") return "helm";
  if (["argoproj.io/Application", "kustomize.toolkit.fluxcd.io/Kustomization", "helm.toolkit.fluxcd.io/HelmRelease"].includes(`${resource.api_group}/${resource.kind}`))
    return "gitops";
  return "manifest";
}

/** 解析控制器报告的资源同步差异。 */
export function driftedResources(value: string): { group: string; kind: string; namespace: string; name: string; status: string }[] {
  if (!value) return []
  try {
    const records = JSON.parse(value)
    return Array.isArray(records) ? records : []
  } catch {
    return []
  }
}
