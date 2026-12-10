<template>
  <el-tabs v-model="active" class="kube-tabs">
    <el-tab-pane name="cluster_info" :label="t('manager.kube.tab.cluster_info')" lazy><KubeTable v-if="active === 'cluster_info'" :config="clusterInfoTable" /></el-tab-pane>
    <el-tab-pane name="cluster_credential" :label="t('manager.kube.tab.cluster_credential')" lazy><KubeTable v-if="active === 'cluster_credential'" :config="clusterCredentialTable" /></el-tab-pane>
    <el-tab-pane name="cluster_data_source" :label="t('manager.kube.tab.cluster_data_source')" lazy><KubeTable v-if="active === 'cluster_data_source'" :config="clusterDataSourceTable" /></el-tab-pane>
    <el-tab-pane name="cluster_status" :label="t('manager.kube.tab.cluster_status')" lazy><KubeTable v-if="active === 'cluster_status'" :config="clusterStatusTable" /></el-tab-pane>
    <el-tab-pane name="resource_collection" :label="t('manager.kube.tab.resource_collection')" lazy><KubeTable v-if="active === 'resource_collection'" :config="resourceCollectionTable" /></el-tab-pane>
  </el-tabs>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import KubeTable from "../../../components/kube/KubeTable.vue";
import { clusterInfoTable } from "../../../components/kube/cluster_info";
import { clusterCredentialTable } from "../../../components/kube/cluster_credential";
import { clusterDataSourceTable } from "../../../components/kube/cluster_data_source";
import { clusterStatusTable } from "../../../components/kube/cluster_status";
import { resourceCollectionTable } from "../../../components/kube/resource_collection";

defineOptions({ name: "KubeClusters" });
const active = ref("cluster_info");
</script>

<style scoped>
.kube-tabs { display: flex; flex-direction: column; height: 100%; }
.kube-tabs :deep(.el-tabs__content), .kube-tabs :deep(.el-tab-pane) { flex: 1; min-height: 0; height: 100%; }
</style>
