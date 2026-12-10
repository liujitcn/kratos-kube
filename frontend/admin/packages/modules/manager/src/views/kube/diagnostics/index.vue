<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/kube/KubeTable.vue";
import { resourceInfoTable } from "../../../components/kube/resource_info";

defineOptions({ name: "KubeDiagnostics" });
const config = { ...resourceInfoTable, filters: { health_statuses: [3, 4, 6] } };
</script>
