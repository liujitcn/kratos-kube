<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/kube/KubeTable.vue";
import { nodeInfoTable } from "../../../components/kube/node_info";

defineOptions({ name: "KubeNodes" });
const config = nodeInfoTable;
</script>
