import type { ClusterServiceDetail } from '../../rpc/manager/admin/v1/cluster_service';
import type { ResourceInfo } from '../../rpc/manager/admin/v1/resource_info';

// Protobuf JSON 会省略空的重复字段，未发布或未部署的应用也需要完整列表。
export function applicationDetail(detail: ClusterServiceDetail): ClusterServiceDetail {
  return { ...detail, versions: detail.versions ?? [], deployments: detail.deployments ?? [] };
}

// 从已采集的资源投影提取交付列表所需的字段。
export function deliveryFields(row: Pick<ResourceInfo, 'api_group' | 'labels' | 'summary'>) {
  const summary = parseFields(row.summary);
  const labels = parseFields(row.labels);
  const helmRelease = summary.helm_release;
  let method = 'Manifest';
  let source = 'Manifest';
  if (row.api_group === 'helm.storage') {
    method = 'Helm';
    source = typeof summary.chart_name === 'string' && summary.chart_name ? [summary.chart_name, summary.chart_version].filter((value) => typeof value === 'string' && value).join(' ') : 'Helm';
  } else if (row.api_group === 'argoproj.io') {
    method = 'GitOps';
    source = 'Argo CD';
  } else if (row.api_group === 'helm.toolkit.fluxcd.io' || row.api_group === 'kustomize.toolkit.fluxcd.io') {
    method = 'GitOps';
    source = 'Flux';
  } else if (typeof helmRelease === 'string' && helmRelease) {
    method = 'Helm';
    source = helmRelease;
  }
  const version = summary.app_version || summary.chart_version || labels['app.kubernetes.io/version'];
  return {
    delivery_method: method,
    delivery_source: source,
    delivery_version: typeof version === 'string' ? version : '',
    delivery_sync_status: (row.api_group === 'helm.storage' || method === 'GitOps') && typeof summary.phase === 'string' ? summary.phase : '',
    delivery_revision: typeof summary.revision === 'string' ? summary.revision : '',
  };
}

function parseFields(raw: string): Record<string, unknown> {
  try {
    const value = JSON.parse(raw);
    return value && typeof value === 'object' && !Array.isArray(value) ? value : {};
  } catch {
    return {};
  }
}
