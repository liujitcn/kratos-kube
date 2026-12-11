<template>
  <div v-loading="loading" class="overview-page">
    <SearchForm v-if="clusters.length" :columns="[{ prop: 'cluster', label: scope.scopeLabel.value }]" :search-col="2" :search="() => {}" :reset="() => {}" :show-operation="false">
      <template #cluster><ClusterScopeSelect v-model="clusterId" :scope="scope" :allowed-ids="clusters.map(item => item.id)" /></template>
    </SearchForm>
    <div class="overview-metrics">
      <el-card shadow="never"><el-statistic :title="t('manager.kube.overview_clusters')" :value="visible.length" /></el-card>
      <el-card shadow="never"><el-statistic :title="t('manager.kube.overview_nodes')" :value="sum('ready_node_count')" :suffix="` / ${sum('node_count')}`" /></el-card>
      <el-card shadow="never"><el-statistic :title="t('manager.kube.overview_pods')" :value="sum('pod_count')" /></el-card>
      <el-card shadow="never"><el-statistic :title="t('manager.kube.overview_alerts')" :value="sum('active_alert_count')" /></el-card>
    </div>
    <template v-if="clusters.length">
      <el-card shadow="never"><template #header>{{ t('manager.kube.tab.metrics') }}</template><MetricTrend :key="clusterId" :cluster-id="clusterId" /></el-card>
      <div class="overview-metrics">
        <el-card v-for="cluster in visible" :key="cluster.id" shadow="never">
          <template #header><strong>{{ scope.label({ cluster_id: cluster.id }) }}</strong> · {{ cluster.environment || '—' }}</template>
          <el-descriptions :column="1">
            <el-descriptions-item :label="t('manager.kube.field.connection_status')"><el-tag :type="Number(cluster.connection_status) === 2 ? 'success' : 'warning'">{{ t(`manager.kube.connection_${Number(cluster.connection_status)}`) }}</el-tag></el-descriptions-item>
            <el-descriptions-item :label="t('manager.kube.field.kube_version')">{{ cluster.kube_version || '—' }}</el-descriptions-item>
            <el-descriptions-item label="CPU"><UsageValue :value="percent(cluster.cpu_usage_percent)" /></el-descriptions-item>
            <el-descriptions-item :label="t('manager.kube.field.memory_usage_percent')"><UsageValue :value="percent(cluster.memory_usage_percent)" /></el-descriptions-item>
            <el-descriptions-item :label="t('manager.kube.field.observed_at')">{{ cluster.observed_at || '—' }}</el-descriptions-item>
          </el-descriptions>
        </el-card>
      </div>
      <el-card shadow="never"><template #header>{{ t('manager.kube.overview_alerts') }}</template><div class="overview-table"><KubeTable :key="`a:${clusterId}`" :config="alerts" /></div></el-card>
      <el-card shadow="never"><template #header>{{ t('manager.kube.overview_issues') }}</template><div class="overview-table"><KubeTable :key="`r:${clusterId}`" :config="issues" /></div></el-card>
    </template>
    <el-card v-else-if="loaded" shadow="never">
      <el-empty :description="t('manager.kube.overview_no_clusters')" />
    </el-card>
  </div>
</template>
<script setup lang="ts">
import SearchForm from "@liujitcn/kratos-admin-core/components/SearchForm/index.vue";
import ClusterScopeSelect from '../../../components/kube/ClusterScopeSelect.vue';
import { useClusterScope } from '../../../components/kube/cluster-scope';
import { computed, onMounted, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { clusterInfoService } from '../../../api/manager/admin/v1/cluster_info';
import type { ClusterOverview } from '../../../rpc/manager/app/v1/cluster_info';
import KubeTable from '../../../components/kube/KubeTable.vue';
import MetricTrend from '../../../components/kube/MetricTrend.vue';
import UsageValue from '../../../components/kube/UsageValue.vue';
import { alertRecordTable } from '../../../components/kube/alert_record';
import { resourceInfoTable } from '../../../components/kube/resource_info';
defineOptions({name:'KubeOverview'});
const clusters = ref<ClusterOverview[]>([]);
const clusterId = ref('');
const scope = useClusterScope();
onMounted(() => scope.load());
const loading = ref(false);
const loaded = ref(false);
const visible = computed(() => clusters.value.filter(cluster => !clusterId.value || cluster.id === clusterId.value));
const alerts = computed(() => ({...alertRecordTable, filters: {cluster_id: clusterId.value,status:2}}));
const issues = computed(() => ({...resourceInfoTable, filters: {cluster_id: clusterId.value,category:3,health_statuses:[3,4,6]}}));
function sum(key:'node_count'|'ready_node_count'|'pod_count'|'active_alert_count') {return visible.value.reduce((value, cluster) => value + Number(cluster[key] ?? 0),0);}
function percent(value:string) {return value === '' ? undefined : Number(value);}
async function reload() {
  loading.value = true;
  try {
    clusters.value = (await clusterInfoService.ListClusterOverview({})).clusters ?? [];
    loaded.value = true;
  } finally {
    loading.value = false;
  }
}
onMounted(reload);
</script>
<style scoped>
.overview-page { display:flex; flex-direction:column; gap:12px; height:100%; overflow:auto; }
.overview-page > * { flex-shrink: 0; }
.overview-metrics {display:grid; grid-template-columns:repeat(auto-fit,minmax(225px,1fr)); gap:12px; }
.overview-table {height:420px;}
</style>
