<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { nodeInfoTable } from "../../../components/clusters/node_info";

defineOptions({ name: "KubeNodes" });
const config = nodeInfoTable;
</script>
