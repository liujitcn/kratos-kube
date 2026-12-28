<template>
  <div class="capacity-page kube-search-page" v-loading="loading">
    <SearchForm :columns="[
      { prop: 'cluster', label: scope.scopeLabel.value },
      { prop: 'capacity_status', label: t('manager.kube.capacity_status') }
    ]" :search-col="{ xs: 1, sm: 2, md: 3, lg: 3, xl: 3 }" :search="load" :reset="resetSearch" :show-operation="true">
      <template #cluster><ClusterScopeSelect v-model="clusterId" :scope="scope" :allowed-ids="rows.map(row => row.id)" /></template>
      <template #capacity_status>
        <el-select v-model="capacityStatus">
          <el-option value="all" :label="t('manager.kube.capacity_status_all')" />
          <el-option value="warning" :label="t('manager.kube.capacity_status_warning')" />
          <el-option value="normal" :label="t('manager.kube.capacity_status_normal')" />
        </el-select>
      </template>
    </SearchForm>
    <div class="capacity-stats">
      <el-card shadow="never" class="admin-page-card"><el-statistic :title="t('manager.kube.cpu_capacity')" :value="statistic('cpu_allocatable_millicores', 1000)" /></el-card>
      <el-card shadow="never" class="admin-page-card"><el-statistic :title="t('manager.kube.pending_pod_count')" :value="statistic('pending_pod_count', 1)" /></el-card>
      <el-card shadow="never" class="admin-page-card"><el-statistic :title="t('manager.kube.capacity_warning_count')" :value="warnings" /></el-card>
    </div>
    <el-card shadow="never" class="admin-page-card">
      <div class="no-card kube-inline-table">
        <ProTable row-key="id" :data="visibleRows" :pagination="false" :tool-button="false" :columns="[
          { prop: 'project_id', label: scope.scopeLabel.value, minWidth: 180 },
          { prop: 'cpu_capacity', label: t('manager.kube.cpu_capacity') },
          { prop: 'cpu_requested', label: t('manager.kube.cpu_requested') },
          { prop: 'cpu_usage', label: t('manager.kube.cpu_usage') },
          { prop: 'memory_capacity', label: t('manager.kube.memory_capacity') },
          { prop: 'memory_requested', label: t('manager.kube.memory_requested') },
          { prop: 'memory_usage', label: t('manager.kube.memory_usage') },
          { prop: 'synced', label: t('manager.kube.field.last_synced_at') },
          { prop: 'operation', label: t('common.field.action'), fixed: 'right', cellType: 'actions', actions: [
            { label: t('manager.kube.capacity_recommendations'), type: 'primary', link: true, icon: DataAnalysis, onClick: ({ row }) => openRecommendations(row.id) }
          ] }
        ]">
          <template #project_id="{row}">{{ scope.label({ cluster_id: row.id, cluster_name: row.name }) }}</template>
          <template #cpu_capacity="{row}">{{ number(row.summary.cpu_allocatable_millicores, 1000) }}</template>
          <template #cpu_requested="{row}"><UsageValue :value="row.summary.cpu_request_percent" /></template>
          <template #cpu_usage="{row}"><UsageValue :value="row.summary.cpu_usage_percent" /></template>
          <template #memory_capacity="{row}">{{ number(row.summary.memory_allocatable_bytes, 1024 ** 3) }}</template>
          <template #memory_requested="{row}"><UsageValue :value="row.summary.memory_request_percent" /></template>
          <template #memory_usage="{row}"><UsageValue :value="row.summary.memory_usage_percent" /></template>
        </ProTable>
      </div>
    </el-card>
    <ProDrawer
      v-model="recommendationsVisible"
      :title="`${scope.label({ cluster_id: recommendationId })} · ${t('manager.kube.capacity_recommendations')}`"
      :size="1100"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
    >
      <el-alert :title="t('manager.kube.capacity_recommendation_basis')" type="info" :closable="false" />
      <el-empty v-if="!recommendations?.available" :description="t('manager.kube.no_metrics')" />
      <div v-else class="no-card kube-inline-table">
        <ProTable row-key="rowKey" :data="keyedRows(recommendations.items, 'workload_id', 'resource')" :pagination="false" :tool-button="false" :columns="[
          { prop: 'namespace', label: t('manager.kube.field.namespace') },
          { prop: 'workload_name', label: t('manager.kube.field.name') },
          { prop: 'workload_kind', label: t('manager.kube.field.kind') },
          { prop: 'resource', label: t('manager.kube.field.category') },
          { prop: 'capacity_current_request', label: t('manager.kube.capacity_current_request') },
          { prop: 'capacity_suggested_request', label: t('manager.kube.capacity_suggested_request') }
        ]">
          <template #capacity_current_request="{row}">{{ requestValue(row.resource, row.current_request) }}</template>
          <template #capacity_suggested_request="{row}">{{ requestValue(row.resource, row.suggested_request) }}</template>
        </ProTable>
      </div>
    </ProDrawer>
  </div>
</template>
<script setup lang="ts">
import { displayTime } from '../../components/shared/display-fields';
import { DataAnalysis } from '@element-plus/icons-vue';
import SearchForm from "@liujitcn/kratos-admin-core/components/SearchForm/index.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import ClusterScopeSelect from '../../components/clusters/ClusterScopeSelect.vue';
import ProDrawer from '@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue';
import { useClusterScope } from '../../components/clusters/cluster-scope';
import { computed, onMounted, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { clusterInfoService } from '../../api/manager/admin/v1/cluster_info';
import { clusterStatusService } from '../../api/manager/admin/v1/cluster_status';
import type { GetCapacityRecommendationsResponse } from '../../rpc/manager/admin/v1/cluster_status';
import { pageRequest } from '../../components/shared/types';
import { keyedRows } from '../../components/shared/table-rows';
import UsageValue from '../../components/monitoring/UsageValue.vue';

defineOptions({ name: 'KubeCapacity' });
type CapacityStatus = 'all' | 'warning' | 'normal';
type CapacityRow = { id: string; name: string; summary: Record<string, number>; synced: string };

const loading = ref(false);
const recommendationsVisible = ref(false);
const recommendationId = ref('');
const clusterId = ref('');
const capacityStatus = ref<CapacityStatus>('all');
const scope = useClusterScope();
onMounted(() => scope.load());
const rows = ref<CapacityRow[]>([]);
const recommendations = ref<GetCapacityRecommendationsResponse>();
const warningKeys = ['cpu_usage_percent', 'memory_usage_percent', 'cpu_request_percent', 'memory_request_percent'];
const hasWarning = (row: CapacityRow) => warningKeys.some(key => (row.summary[key] ?? 0) >= 85);
const visibleRows = computed(() => rows.value.filter(row => {
  if (clusterId.value && row.id !== clusterId.value) return false;
  if (capacityStatus.value === 'warning') return hasWarning(row);
  return capacityStatus.value !== 'normal' || !hasWarning(row);
}));
const warnings = computed(() => visibleRows.value.filter(hasWarning).length);
let generation = 0;

function number(value: unknown, unit: number) { return typeof value === 'number' ? (value / unit).toFixed(2) : '—'; }
function statistic(key: string, unit: number) {
  const values = visibleRows.value.map(row => row.summary[key]);
  return values.length && values.every(value => typeof value === 'number') ? Number((values.reduce((sum, value) => sum + value, 0) / unit).toFixed(2)) : '—';
}
function requestValue(resource: string, value: string) { return resource === 'cpu' ? `${value}m` : `${(Number(value) / 1024 ** 2).toFixed(1)} MiB`; }
/** 只在点击行操作时查询建议，关闭抽屉后保留原列表的筛选范围。 */
async function openRecommendations(id: string) {
  const current = ++generation;
  const response = await clusterStatusService.GetCapacityRecommendations({ cluster_id: id, namespace: '' });
  if (current !== generation) return;
  recommendationId.value = id;
  recommendations.value = response;
  recommendationsVisible.value = true;
}
function resetSearch() {
  clusterId.value = "";
  capacityStatus.value = 'all';
  void load();
}
/** 加载集群容量列表，刷新时丢弃旧列表发起的建议请求。 */
async function load() {
  generation++;
  loading.value = true;
  try {
    const [clusters, statuses] = await Promise.all([clusterInfoService.PageClusterInfo(pageRequest({ page_size: 100 })), clusterStatusService.PageClusterStatus(pageRequest({ page_size: 100 }))]);
    const names = new Map((clusters.cluster_infos ?? []).filter(item => Number(item.status) === 1).map(item => [item.id, item.name]));
    rows.value = (statuses.cluster_statuses ?? []).filter(item => names.has(item.cluster_id)).map(item => {
      let summary = {};
      try { summary = JSON.parse(item.summary || '{}') ?? {}; } catch {}
      return { id: item.cluster_id, name: names.get(item.cluster_id) || '', summary, synced: displayTime(item.last_synced_at) };
    });
    if (clusterId.value && !rows.value.some(row => row.id === clusterId.value)) clusterId.value = '';
  } finally { loading.value = false; }
}
onMounted(load);
</script>
<style scoped>
.capacity-page { display: flex; flex-direction: column; gap: 12px; height: 100%; overflow: auto; }
.capacity-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 12px; }
</style>
