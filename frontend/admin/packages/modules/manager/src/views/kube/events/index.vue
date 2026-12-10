<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/kube/KubeTable.vue";
import { resourceEventTable } from "../../../components/kube/resource_event";

defineOptions({ name: "KubeEvents" });
const config = { ...resourceEventTable, filters: {} };
</script>
