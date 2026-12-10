<template>
  <div v-loading="loading" class="cost-page">
    <el-card shadow="never">
      <el-space wrap>
        <ClusterScopeSelect v-model="clusterId" :scope="scope" :allowed-ids="clusters.map(source => source.cluster_id)" style="width: 250px" @change="load" />
        <el-input v-model="namespace" clearable :placeholder="t('manager.kube.field.namespace')" style="width: 220px" @keyup.enter="load" @clear="load" />
        <el-radio-group v-model="windowDays" @change="load">
          <el-radio-button :value="0">{{ t('manager.kube.cost_month') }}</el-radio-button>
          <el-radio-button :value="7">7d</el-radio-button>
          <el-radio-button :value="30">30d</el-radio-button>
        </el-radio-group>
        <el-button @click="load">{{ t('manager.kube.refresh') }}</el-button>
      </el-space>
    </el-card>
    <div class="cost-stats">
      <el-card shadow="never"><el-statistic :title="t('manager.kube.cost_total')" :value="total" :precision="2" /></el-card>
      <el-card shadow="never"><el-statistic :title="t('manager.kube.cost_daily')" :value="total / duration" :precision="2" /></el-card>
      <el-card shadow="never"><el-statistic :title="t('manager.kube.cost_connected')" :value="connected" /></el-card>
    </div>
    <el-alert v-if="sources.some(item => item.enabled && Number(item.connection_status) !== 2)" type="warning" :closable="false" :title="t('manager.kube.cost_partial')" />
    <el-card shadow="never">
      <template #header>{{ t('manager.kube.cost_breakdown') }}</template>
      <el-table :data="items" border>
        <el-table-column :label="scope.scopeLabel.value" min-width="180"><template #default="{row}">{{ scope.label(row) }}</template></el-table-column>
        <el-table-column prop="namespace" :label="t('manager.kube.field.namespace')" min-width="150" />
        <el-table-column v-for="column in columns" :key="column" :label="t(`manager.kube.cost_${column}`)" align="right" min-width="110">
          <template #default="{ row }">{{ Number(row[column]).toFixed(2) }}</template>
        </el-table-column>
      </el-table>
    </el-card>
    <el-card shadow="never">
      <template #header>{{ t('manager.kube.cost_sources') }}</template>
      <el-table :data="sources" border>
        <el-table-column :label="scope.scopeLabel.value" min-width="180"><template #default="{row}">{{ scope.label(row) }}</template></el-table-column>
        <el-table-column prop="name" :label="t('manager.kube.cost_sources')" />
        <el-table-column :label="t('manager.kube.field.status')">
          <template #default="{ row }">
            <el-tag :type="!row.configured || !row.enabled ? 'info' : Number(row.connection_status) === 2 ? 'success' : 'danger'">
              {{ t(`manager.kube.cost_${!row.configured ? 'unconfigured' : !row.enabled ? 'disabled' : Number(row.connection_status) === 2 ? 'online' : 'unavailable'}`) }}
            </el-tag>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
<script setup lang="ts">
import ClusterScopeSelect from '../../../components/kube/ClusterScopeSelect.vue';
import { useClusterScope } from '../../../components/kube/cluster-scope';
import { computed, onMounted, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { clusterDataSourceService } from '../../../api/manager/admin/v1/cluster_data_source';
import type { ClusterCostRow, ClusterCostSource } from '../../../rpc/manager/admin/v1/cluster_data_source';
defineOptions({ name: 'KubeCost' });
const clusterId = ref('');
const scope = useClusterScope();
onMounted(() => scope.load());
const namespace = ref('');
const windowDays = ref(0);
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
  const start = windowDays.value ? new Date(end.getTime() - windowDays.value * 86400000) : new Date(end.getFullYear(), end.getMonth(), 1);
  if (start >= end) start.setTime(end.getTime() - 1000);
  loading.value = true;
  try {
    const response = await clusterDataSourceService.QueryClusterCost({ cluster_id: clusterId.value, namespace: namespace.value, start_time: start.toISOString(), end_time: end.toISOString() });
    if (current === generation) {
      items.value = response.items ?? [];
      sources.value = response.sources ?? [];
      if (!clusterId.value) clusters.value = sources.value;
      duration.value = Math.max(1, (end.getTime() - start.getTime()) / 86400000);
    }
  } finally { if (current === generation) loading.value = false; }
}
onMounted(load);
</script>
<style scoped>
.cost-page { display: flex; flex-direction: column; gap: 12px; height: 100%; overflow: auto; }
.cost-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 12px; }
</style>
