<template>
  <div class="kube-monitor">
    <el-card shadow="never">
      <ClusterScopeSelect v-model="clusterId" :scope="scope" :allowed-ids="clusters.map(item => item.id)" style="width: 250px" />
      <MetricTrend :cluster-id="clusterId" />
    </el-card>
    <div class="kube-monitor-table"><KubeTable :key="clusterId" :config="config" /></div>
  </div>
</template>
<script setup lang="ts">
import ClusterScopeSelect from '../../../components/kube/ClusterScopeSelect.vue';
import { useClusterScope } from '../../../components/kube/cluster-scope';
import { computed, onMounted, ref } from 'vue';
import KubeTable from '../../../components/kube/KubeTable.vue';
import MetricTrend from '../../../components/kube/MetricTrend.vue';
import { clusterStatusTable } from '../../../components/kube/cluster_status';
import { clusterInfoService } from '../../../api/manager/admin/v1/cluster_info';
import { pageRequest } from '../../../components/kube/types';
import type { ClusterInfo } from '../../../rpc/manager/admin/v1/cluster_info';
defineOptions({ name: 'KubeMonitor' });
const clusterId = ref('');
const scope = useClusterScope();
onMounted(() => scope.load());
const clusters = ref<ClusterInfo[]>([]);
const config = computed(() => ({ ...clusterStatusTable, filters: { cluster_id: clusterId.value } }));
onMounted(async () => { clusters.value = (await clusterInfoService.PageClusterInfo(pageRequest({ page_size: 100 }))).cluster_infos ?? []; });
</script>
<style scoped>
.kube-monitor { display: flex; flex-direction: column; gap: 12px; height: 100%; overflow: auto; }
.kube-monitor-table { min-height: 420px; flex: 1; }
</style>
