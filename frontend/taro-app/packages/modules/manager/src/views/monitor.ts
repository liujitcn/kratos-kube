import { getCurrentLocale } from "@liujitcn/kratos-taro-app-core";
import type { MonitorOverview as ResourceOverview, MonitorQuery as ListResourceRequest } from "../api/monitor";

/** 按当前语言格式化数值（千分位与小数分隔符随 locale 变化）。 */
function formatNumber(value: number): string {
  try {
    return new Intl.NumberFormat(getCurrentLocale(), { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(value);
  } catch {
    return value.toFixed(1);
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
export function viewKey(page: string): string {
  return page === "home" ? "HOME" : `KUBE_${page.toUpperCase()}`;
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
  if (["alerts", "active_alerts", "history_alerts"].includes(view))
    return severity[resource.severity] || "unknown";
  if (view === "events") return event[resource.status] || "unknown";
  if (view === "timeline") return change[resource.status] || "unknown";
  return healthKey(resource.health_status);
}
export const relationshipTabs = ["pods", "topology", "related", "logs"];
export const listTabs = ["events", "timeline", ...relationshipTabs];

export function detailView(view: string): string {
  if (view === "events") return "event";
  if (view === "timeline") return "change";
  if (["alerts", "active_alerts", "history_alerts"].includes(view))
    return "alert";
  if (view === "release" || view === "helm" || view === "gitops")
    return "delivery";
  return "detail";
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
    lifecycle_status: "",
    page_num,
    page_size: 20,
    resource_uid,
    related_uid,
  };
}
export function gib(bytes: string): string {
  return bytes && Number.isFinite(Number(bytes))
    ? formatNumber(Number(bytes) / 1073741824)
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
