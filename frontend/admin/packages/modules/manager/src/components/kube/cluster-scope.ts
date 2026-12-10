import { computed, ref } from 'vue';
import { useTenantProjectScope } from '@liujitcn/kratos-admin-system';
import { clusterInfoService } from '../../api/manager/admin/v1/cluster_info';
import type { ClusterInfoOption } from '../../rpc/manager/admin/v1/cluster_info';

/** 使用授权项目目录和集群接入信息统一处理搜索及列表名称。 */
export function useClusterScope() {
  const scope = useTenantProjectScope({ resourceLabelKey: 'manager.kube.field.cluster_id' });
  const clusters = ref<ClusterInfoOption[]>([]);
  const clusterMap = computed(() => new Map(clusters.value.map(item => [item.id, item])));

  async function load() {
    const [, response] = await Promise.all([scope.loadOptions(), clusterInfoService.OptionClusterInfo({})]);
    clusters.value = response.items ?? [];
  }

  function normalize(value?: string) {
    if (!value) return { tenant_id: '', project_id: '' };
    if (!scope.isDefaultTenant.value) return { tenant_id: '', project_id: value };
    const [type, tenantId, projectId] = value.split(':');
    return { tenant_id: tenantId ?? '', project_id: type === 'project' ? projectId ?? '' : '' };
  }

  function label(row: { tenant_id?: unknown; project_id?: unknown; cluster_id?: unknown; id?: unknown; name?: unknown }) {
    const cluster = clusterMap.value.get(String(row.cluster_id ?? row.id ?? ''));
    const tenantId = String(row.tenant_id || cluster?.tenant_id || '');
    const projectId = String(row.project_id || cluster?.project_id || '');
    const info = scope.displayMap.value.get(`${scope.isDefaultTenant.value ? tenantId : '0'}:${projectId}`);
    const projectName = info?.projectName || cluster?.name || projectId || '—';
    return scope.isDefaultTenant.value && info?.tenantName ? `${info.tenantName} / ${projectName}` : projectName;
  }

  return { ...scope, clusters, clusterMap, load, normalize, label };
}

export type ClusterScope = ReturnType<typeof useClusterScope>;
