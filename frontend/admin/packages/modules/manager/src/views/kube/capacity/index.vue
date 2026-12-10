<template>
  <div class="capacity-page" v-loading="loading">
    <el-card shadow="never">
      <el-space wrap>
        <ClusterScopeSelect v-model="clusterId" :scope="scope" :allowed-ids="rows.map(row => row.id)" style="width: 250px" @change="loadRecommendations" />
        <el-button @click="load">{{ t('manager.kube.refresh') }}</el-button>
      </el-space>
    </el-card>
    <div class="capacity-stats">
      <el-card shadow="never"><el-statistic :title="t('manager.kube.cpu_capacity')" :value="statistic('cpu_allocatable_millicores', 1000)" /></el-card>
      <el-card shadow="never"><el-statistic :title="t('manager.kube.pending_pod_count')" :value="statistic('pending_pod_count', 1)" /></el-card>
      <el-card shadow="never"><el-statistic :title="t('manager.kube.capacity_warning_count')" :value="warnings" /></el-card>
    </div>
    <el-card shadow="never">
      <el-table :data="visibleRows" border>
        <el-table-column :label="scope.scopeLabel.value" min-width="180"><template #default="{row}">{{ scope.label({ cluster_id: row.id }) }}</template></el-table-column>
        <el-table-column :label="t('manager.kube.cpu_capacity')"><template #default="{row}">{{ number(row.summary.cpu_allocatable_millicores, 1000) }}</template></el-table-column>
        <el-table-column :label="t('manager.kube.cpu_requested')"><template #default="{row}"><UsageValue :value="row.summary.cpu_request_percent" /></template></el-table-column>
        <el-table-column :label="t('manager.kube.cpu_usage')"><template #default="{row}"><UsageValue :value="row.summary.cpu_usage_percent" /></template></el-table-column>
        <el-table-column :label="t('manager.kube.memory_capacity')"><template #default="{row}">{{ number(row.summary.memory_allocatable_bytes, 1024 ** 3) }}</template></el-table-column>
        <el-table-column :label="t('manager.kube.memory_requested')"><template #default="{row}"><UsageValue :value="row.summary.memory_request_percent" /></template></el-table-column>
        <el-table-column :label="t('manager.kube.memory_usage')"><template #default="{row}"><UsageValue :value="row.summary.memory_usage_percent" /></template></el-table-column>
        <el-table-column :label="t('manager.kube.field.last_synced_at')" prop="synced" />
        <el-table-column :label="t('manager.kube.field.status')"><template #default="{row}"><el-button link type="primary" @click="selectCluster(row.id)">{{ t('manager.kube.capacity_recommendations') }}</el-button></template></el-table-column>
      </el-table>
    </el-card>
    <el-card shadow="never" v-loading="recommendationLoading">
      <template #header>{{ t('manager.kube.capacity_recommendations') }}</template>
      <el-alert :title="t('manager.kube.capacity_recommendation_basis')" type="info" :closable="false" />
      <el-empty v-if="!clusterId" :description="t('manager.kube.capacity_select_cluster')" />
      <el-empty v-else-if="!recommendations?.available" :description="t('manager.kube.no_metrics')" />
      <el-table v-else :data="recommendations.items" border>
        <el-table-column prop="namespace" :label="t('manager.kube.field.namespace')" />
        <el-table-column prop="workload_name" :label="t('manager.kube.field.name')" />
        <el-table-column prop="workload_kind" :label="t('manager.kube.field.kind')" />
        <el-table-column prop="resource" :label="t('manager.kube.field.category')" />
        <el-table-column :label="t('manager.kube.capacity_current_request')"><template #default="{row}">{{ requestValue(row.resource, row.current_request) }}</template></el-table-column>
        <el-table-column :label="t('manager.kube.capacity_suggested_request')"><template #default="{row}">{{ requestValue(row.resource, row.suggested_request) }}</template></el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
<script setup lang="ts">
import ClusterScopeSelect from '../../../components/kube/ClusterScopeSelect.vue';
import { useClusterScope } from '../../../components/kube/cluster-scope';
import { computed, onMounted, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { clusterInfoService } from '../../../api/manager/admin/v1/cluster_info';
import { clusterStatusService } from '../../../api/manager/admin/v1/cluster_status';
import type { GetCapacityRecommendationsResponse } from '../../../rpc/manager/admin/v1/cluster_status';
import { pageRequest } from '../../../components/kube/types';
import UsageValue from '../../../components/kube/UsageValue.vue';

defineOptions({ name: 'KubeCapacity' });
const loading = ref(false);
const recommendationLoading = ref(false);
const clusterId = ref('');
const scope = useClusterScope();
onMounted(() => scope.load());
const rows = ref<{ id: string; name: string; summary: Record<string, number>; synced: string }[]>([]);
const recommendations = ref<GetCapacityRecommendationsResponse>();
const visibleRows = computed(() => clusterId.value ? rows.value.filter(row => row.id === clusterId.value) : rows.value);
const warnings = computed(() => visibleRows.value.filter(row => ['cpu_usage_percent', 'memory_usage_percent', 'cpu_request_percent', 'memory_request_percent'].some(key => (row.summary[key] ?? 0) >= 85)).length);
let generation = 0;

function number(value: unknown, unit: number) { return typeof value === 'number' ? (value / unit).toFixed(2) : '—'; }
function statistic(key: string, unit: number) {
  const values = visibleRows.value.map(row => row.summary[key]);
  return values.length && values.every(value => typeof value === 'number') ? Number((values.reduce((sum, value) => sum + value, 0) / unit).toFixed(2)) : '—';
}
function requestValue(resource: string, value: string) { return resource === 'cpu' ? `${value}m` : `${(Number(value) / 1024 ** 2).toFixed(1)} MiB`; }
function selectCluster(id: string) { clusterId.value = id; void loadRecommendations(); }
async function loadRecommendations() {
  const current = ++generation;
  recommendations.value = undefined;
  recommendationLoading.value = Boolean(clusterId.value);
  if (!clusterId.value) return;
  try {
    const response = await clusterStatusService.GetCapacityRecommendations({ cluster_id: clusterId.value, namespace: '' });
    if (current === generation) recommendations.value = response;
  } finally {
    if (current === generation) recommendationLoading.value = false;
  }
}
async function load() {
  loading.value = true;
  try {
    const [clusters, statuses] = await Promise.all([clusterInfoService.PageClusterInfo(pageRequest({ page_size: 100 })), clusterStatusService.PageClusterStatus(pageRequest({ page_size: 100 }))]);
    const names = new Map(clusters.cluster_infos.filter(item => Number(item.status) === 1).map(item => [item.id, item.name]));
    rows.value = statuses.cluster_statuses.filter(item => names.has(item.cluster_id)).map(item => {
      let summary = {};
      try { summary = JSON.parse(item.summary || '{}') ?? {}; } catch {}
      return { id: item.cluster_id, name: names.get(item.cluster_id) ?? item.cluster_id, summary, synced: item.last_synced_at };
    });
    if (clusterId.value && !rows.value.some(row => row.id === clusterId.value)) clusterId.value = '';
    await loadRecommendations();
  } finally { loading.value = false; }
}
onMounted(load);
</script>
<style scoped>
.capacity-page { display: flex; flex-direction: column; gap: 12px; height: 100%; overflow: auto; }
.capacity-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 12px; }
</style>
