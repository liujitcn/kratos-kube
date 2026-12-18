<template>
  <div v-loading="loading" class="cost-page kube-search-page">
    <SearchForm :columns="searchColumns" :search-param="searchParams" :search-col="{ xs: 1, sm: 2, md: 2, lg: 3, xl: 4 }" :search="load" :reset="resetSearch">
      <template #cluster><ClusterScopeSelect v-model="clusterId" :scope="scope" :allowed-ids="clusters.map(source => source.cluster_id)" @change="load" /></template>
    </SearchForm>
    <div class="cost-stats">
      <el-card shadow="never" class="admin-page-card"><el-statistic :title="t('manager.kube.cost_total')" :value="total" :precision="2" /></el-card>
      <el-card shadow="never" class="admin-page-card"><el-statistic :title="t('manager.kube.cost_daily')" :value="total / duration" :precision="2" /></el-card>
      <el-card shadow="never" class="admin-page-card"><el-statistic :title="t('manager.kube.cost_connected')" :value="connected" /></el-card>
    </div>
    <el-alert v-if="sources.some(item => item.enabled && Number(item.connection_status) !== 2)" type="warning" :closable="false" :title="t('manager.kube.cost_partial')" />
    <el-card shadow="never" class="admin-page-card">
      <template #header>{{ t('manager.kube.cost_breakdown') }}</template>
      <div class="no-card kube-inline-table">
        <ProTable row-key="rowKey" :data="keyedRows(items, 'cluster_id', 'namespace')" :pagination="false" :tool-button="false" :columns="[
          { prop: 'project_id', label: scope.scopeLabel.value, minWidth: 180 },
          { prop: 'namespace', label: t('manager.kube.field.namespace'), minWidth: 150 },
          ...columns.map(column => ({ prop: column, label: t(`manager.kube.cost_${column}`), align: 'right' as const, minWidth: 110, render: ({ row }: RenderScope) => Number(row[column]).toFixed(2) }))
        ]">
          <template #project_id="{row}">{{ scope.label(row) }}</template>
        </ProTable>
      </div>
    </el-card>
    <el-card shadow="never" class="admin-page-card">
      <template #header>{{ t('manager.kube.cost_sources') }}</template>
      <div class="no-card kube-inline-table">
        <ProTable row-key="cluster_id" :data="sources" :pagination="false" :tool-button="false" :columns="[
          { prop: 'project_id', label: scope.scopeLabel.value, minWidth: 180 },
          { prop: 'name', label: t('manager.kube.cost_sources') },
          { prop: 'status', label: t('manager.kube.field.status') }
        ]">
          <template #project_id="{row}">{{ scope.label(row) }}</template>
          <template #status="{ row }">
              <el-tag :type="!row.configured || !row.enabled ? 'info' : Number(row.connection_status) === 2 ? 'success' : 'danger'">
                {{ t(`manager.kube.cost_${!row.configured ? 'unconfigured' : !row.enabled ? 'disabled' : Number(row.connection_status) === 2 ? 'online' : 'unavailable'}`) }}
              </el-tag>
            </template>
        </ProTable>
      </div>
    </el-card>
  </div>
</template>
<script setup lang="ts">
import SearchForm from "@liujitcn/kratos-admin-core/components/SearchForm/index.vue";
import type { ColumnProps, RenderScope } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import ClusterScopeSelect from '../../components/clusters/ClusterScopeSelect.vue';
import { useClusterScope } from '../../components/clusters/cluster-scope';
import { keyedRows } from '../../components/shared/table-rows';
import { computed, onMounted, reactive, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { clusterDataSourceService } from '../../api/manager/admin/v1/cluster_data_source';
import type { ClusterCostRow, ClusterCostSource } from '../../rpc/manager/admin/v1/cluster_data_source';
defineOptions({ name: 'KubeCost' });
const clusterId = ref('');
const scope = useClusterScope();
onMounted(() => scope.load());
const searchParams = reactive({ namespace: '', windowDays: 0 });
const searchColumns = computed<ColumnProps[]>(() => [
  { prop: 'cluster', label: scope.scopeLabel.value },
  { prop: 'namespace', label: t('manager.kube.field.namespace'), search: { el: 'input', props: { onClear: load, onKeyup: (event: KeyboardEvent) => { if (event.key === "Enter") void load(); } } } },
  { prop: 'windowDays', label: t('manager.kube.cost_period'), search: { el: 'radio', props: { optionType: 'button', onChange: load }, enum: [
    { value: 0, label: t('manager.kube.cost_month') }, { value: 7, label: '7d' }, { value: 30, label: '30d' }
  ] } },
]);
const duration = ref(1);
const loading = ref(false);
const items = ref<ClusterCostRow[]>([]);
const sources = ref<ClusterCostSource[]>([]);
const clusters = ref<ClusterCostSource[]>([]);
const columns = ['cpu', 'memory', 'storage', 'total'] as const;
const total = computed(() => items.value.reduce((sum, item) => sum + item.total, 0));
const connected = computed(() => sources.value.filter(item => Number(item.connection_status) === 2).length);
let generation = 0;
async function load() {
  const current = ++generation;
  const end = new Date();
  const start = searchParams.windowDays ? new Date(end.getTime() - searchParams.windowDays * 86400000) : new Date(end.getFullYear(), end.getMonth(), 1);
  if (start >= end) start.setTime(end.getTime() - 1000);
  loading.value = true;
  try {
    const response = await clusterDataSourceService.QueryClusterCost({ cluster_id: clusterId.value, namespace: searchParams.namespace, start_time: start.toISOString(), end_time: end.toISOString() });
    if (current === generation) {
      items.value = response.items ?? [];
      sources.value = response.sources ?? [];
      if (!clusterId.value) clusters.value = sources.value;
      duration.value = Math.max(1, (end.getTime() - start.getTime()) / 86400000);
    }
  } finally { if (current === generation) loading.value = false; }
}
function resetSearch() {
  clusterId.value = "";
  searchParams.namespace = "";
  searchParams.windowDays = 0;
  void load();
}
onMounted(load);
</script>
<style scoped>
.cost-page { display: flex; flex-direction: column; gap: 12px; height: 100%; overflow: auto; }
.cost-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 12px; }
</style>
