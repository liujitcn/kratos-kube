<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/kube/KubeTable.vue";
import { resourceChangeTable } from "../../../components/kube/resource_change";

defineOptions({ name: "KubeTimeline" });
const config = { ...resourceChangeTable, filters: {} };
</script>
