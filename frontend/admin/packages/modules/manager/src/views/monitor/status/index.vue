<template>
  <KubeTable :config="clusterStatusTable" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { clusterStatusTable } from "../../../components/clusters/cluster_status";

defineOptions({ name: "KubeMonitorStatus" });
</script>
