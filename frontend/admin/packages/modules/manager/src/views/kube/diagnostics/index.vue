<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { resourceInfoTable } from "../../../components/resources/resource_info";

defineOptions({ name: "KubeDiagnostics" });
const config = { ...resourceInfoTable, initialDetailTab: "diagnosis", filters: { health_statuses: [3, 4, 6] } };
</script>
