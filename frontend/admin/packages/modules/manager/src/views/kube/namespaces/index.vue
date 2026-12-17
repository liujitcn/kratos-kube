<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { resourceInfoTable } from "../../../components/resources/resource_info";

defineOptions({ name: "KubeNamespaces" });
const config = { ...resourceInfoTable, filters: {"category": 1} };
</script>
