<template>
  <el-tabs v-model="active" class="kube-tabs">
    <el-tab-pane name="cluster_status" :label="t('manager.kube.tab.cluster_status')" lazy><KubeTable v-if="active === 'cluster_status'" :config="clusterStatusTable" /></el-tab-pane>
    <el-tab-pane name="resource_collection" :label="t('manager.kube.tab.resource_collection')" lazy><KubeTable v-if="active === 'resource_collection'" :config="resourceCollectionTable" /></el-tab-pane>
  </el-tabs>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import KubeTable from "../../../components/resources/KubeTable.vue";
import { clusterStatusTable } from "../../../components/clusters/cluster_status";
import { resourceCollectionTable } from "../../../components/clusters/resource_collection";

defineOptions({ name: "KubeClusterStatus" });
const active = ref("cluster_status");
</script>

<style scoped>
.kube-tabs { display: flex; flex-direction: column; height: 100%; }
.kube-tabs :deep(.el-tabs__content), .kube-tabs :deep(.el-tab-pane) { flex: 1; min-height: 0; height: 100%; }
</style>
