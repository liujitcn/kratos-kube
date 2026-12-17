<template>
  <div class="kube-monitor">
    <el-card shadow="never">
      <MetricTrend :cluster-id="clusterId" :fallback-series="fallbackSeries" />
    </el-card>
    <div class="kube-monitor-table"><KubeTable :key="`${clusterId}:${clusters.length}`" :config="config" /></div>
  </div>
</template>
<script setup lang="ts">
import ClusterScopeSelect from '../../../components/clusters/ClusterScopeSelect.vue';
import { useClusterScope } from '../../../components/clusters/cluster-scope';
import type { SearchRenderScope } from '@liujitcn/kratos-admin-core/components/ProTable/interface';
import { computed, h, onMounted, ref } from 'vue';
import KubeTable from '../../../components/resources/KubeTable.vue';
import MetricTrend from '../../../components/monitoring/MetricTrend.vue';
import { clusterStatusTable } from '../../../components/clusters/cluster_status';
import { clusterInfoService } from '../../../api/manager/admin/v1/cluster_info';
import { pageRequest } from '../../../components/shared/types';
import type { ClusterInfo } from '../../../rpc/manager/admin/v1/cluster_info';
import type { MetricTrend as MetricTrendSeries } from '../../../rpc/manager/app/v1/metrics';
defineOptions({ name: 'KubeMonitor' });
const clusterId = ref('');
const scope = useClusterScope();
onMounted(() => scope.load());
const clusters = ref<ClusterInfo[]>([]);
const fallbackSeries = ref<MetricTrendSeries[]>([]);
/** 将监控集群切换合并到状态列表的 ProTable 搜索区。 */
const renderClusterSearch = ({ searchParam }: SearchRenderScope) => h(ClusterScopeSelect, {
  scope,
  modelValue: String(searchParam.cluster || clusterId.value),
  allowedIds: clusters.value.map(item => item.id),
  'onUpdate:modelValue': (value: string | undefined) => {
    searchParam.cluster = value ?? '';
    clusterId.value = value ?? '';
  },
});
const config = computed(() => ({
  ...clusterStatusTable,
  showScopeSearch: false,
  search: ['cluster', 'keyword'],
  searchOnly: ['cluster'],
  searchConfig: {
    ...(clusterStatusTable.searchConfig ?? {}),
    cluster: { label: scope.scopeLabel.value, key: 'cluster', order: 1, defaultValue: clusterId.value, render: renderClusterSearch },
  },
  filters: { cluster_id: clusterId.value },
}));
onMounted(async () => {
  const response = await clusterInfoService.PageClusterInfo(pageRequest({ page_size: 100 }));
  clusters.value = response.cluster_infos ?? [];
  fallbackSeries.value = (response.overviews ?? []).flatMap(overview => {
    // 空字符串代表采集不到该指标，不能被 Number 转换成误导性的 0。
    const points = (metric: 'cpu_usage_percent' | 'memory_usage_percent') => {
      const raw = overview[metric];
      if (!raw || !overview.observed_at) return [];
      const value = Number(raw);
      return Number.isFinite(value) ? [{ time: overview.observed_at, value }] : [];
    };
    return [
      { cluster_id: overview.id, cluster_name: overview.name, metric: 'cpu', points: points('cpu_usage_percent') },
      { cluster_id: overview.id, cluster_name: overview.name, metric: 'memory', points: points('memory_usage_percent') },
    ].filter(item => item.points.length);
  });
});
</script>
<style scoped>
.kube-monitor { display: flex; flex-direction: column; gap: 12px; height: 100%; overflow: auto; }
.kube-monitor-table { min-height: 420px; flex: 1; }
</style>
