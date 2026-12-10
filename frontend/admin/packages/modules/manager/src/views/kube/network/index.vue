<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/kube/KubeTable.vue";
import { resourceInfoTable } from "../../../components/kube/resource_info";

defineOptions({ name: "KubeNetwork" });
const config = { ...resourceInfoTable, filters: {"category": 4} };
</script>
