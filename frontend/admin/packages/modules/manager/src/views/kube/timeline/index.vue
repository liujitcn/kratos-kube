<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { resourceChangeTable } from "../../../components/resources/resource_change";

defineOptions({ name: "KubeTimeline" });
const config = { ...resourceChangeTable, filters: {} };
</script>
