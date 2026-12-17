import { computed, ref } from 'vue';
import { useTenantScope } from '@liujitcn/kratos-admin-core/tenant';
import { useTenantProjectScope } from '@liujitcn/kratos-admin-system';
import { clusterInfoService } from '../../api/manager/admin/v1/cluster_info';
import type { ClusterInfoOption } from '../../rpc/manager/admin/v1/cluster_info';
import { scopeName } from '../shared/display-fields';

/** 使用授权项目目录和集群接入信息统一处理搜索及列表名称。 */
export function useClusterScope() {
  const scope = useTenantProjectScope({ resourceLabelKey: 'manager.kube.field.cluster_id' });
  const clusters = ref<ClusterInfoOption[]>([]);
  const clusterMap = computed(() => new Map(clusters.value.map(item => [item.id, item])));

  async function load() {
    // 两个目录的权限独立，任一查询失败时仍可展示另一方提供的名称。
    await Promise.allSettled([scope.loadOptions(), clusterInfoService.OptionClusterInfo({}).then(response => {
      clusters.value = response.items ?? [];
    })]);
  }

  function normalize(value?: string) {
    if (!value) return { tenant_id: '', project_id: '' };
    if (!scope.isDefaultTenant.value) return { tenant_id: '', project_id: value };
    const [type, tenantId, projectId] = value.split(':');
    return { tenant_id: tenantId ?? '', project_id: type === 'project' ? projectId ?? '' : '' };
  }

  function label(row: Parameters<typeof scopeName>[0]) {
    return scopeName(row, scope.isDefaultTenant.value, scope.displayMap.value, clusterMap.value);
  }

  const { currentTenantId } = useTenantScope();
  const projects = computed(() => scope.projectSelections().map(item => {
    const tenant_id = String(item.tenant_id || currentTenantId.value || '');
    const project_id = String(item.project_id);
    return { tenant_id, project_id, label: label({ tenant_id, project_id }) };
  }).filter(item => item.tenant_id && item.label));

  return { ...scope, clusters, clusterMap, projects, load, normalize, label };
}

export type ClusterScope = ReturnType<typeof useClusterScope>;
