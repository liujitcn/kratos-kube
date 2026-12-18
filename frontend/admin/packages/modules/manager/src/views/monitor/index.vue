<template>
  <div class="kube-monitor kube-search-page">
    <SearchForm :columns="[{ prop: 'cluster', label: scope.scopeLabel.value }]" :search-col="{ xs: 1, sm: 2, md: 2, lg: 3, xl: 4 }" :search="search" :reset="resetSearch" :show-operation="true">
      <template #cluster><ClusterScopeSelect v-model="selectedClusterId" :scope="scope" /></template>
    </SearchForm>
    <el-card shadow="never" class="admin-page-card">
      <MetricTrend :cluster-id="clusterId" :fallback-series="fallbackSeries" />
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";
import SearchForm from "@liujitcn/kratos-admin-core/components/SearchForm/index.vue";
import ClusterScopeSelect from "../../components/clusters/ClusterScopeSelect.vue";
import { useClusterScope } from "../../components/clusters/cluster-scope";
import MetricTrend from "../../components/monitoring/MetricTrend.vue";
import { clusterInfoService } from "../../api/manager/admin/v1/cluster_info";
import { pageRequest } from "../../components/shared/types";
import type { MetricTrend as MetricTrendSeries } from "../../rpc/manager/app/v1/metrics";

defineOptions({ name: "KubeMonitor" });

const clusterId = ref("");
const selectedClusterId = ref("");
const scope = useClusterScope();
const fallbackSeries = ref<MetricTrendSeries[]>([]);

onMounted(() => scope.load());

/** 应用监控页选择的租户/集群筛选。 */
function search() {
  clusterId.value = selectedClusterId.value;
}

/** 清空监控页筛选并恢复全部指标。 */
function resetSearch() {
  selectedClusterId.value = "";
  clusterId.value = "";
}

onMounted(async () => {
  const response = await clusterInfoService.PageClusterInfo(pageRequest({ page_size: 100 }));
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
</style>
