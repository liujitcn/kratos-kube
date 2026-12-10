<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/kube/KubeTable.vue";
import { resourceInfoTable } from "../../../components/kube/resource_info";

defineOptions({ name: "KubeStorage" });
const config = { ...resourceInfoTable, filters: {"category": 5} };
</script>
