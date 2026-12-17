<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { resourceEventTable } from "../../../components/resources/resource_event";

defineOptions({ name: "KubeEvents" });
const config = { ...resourceEventTable, filters: {} };
</script>
