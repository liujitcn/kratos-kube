<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { resourceInfoTable } from "../../../components/resources/resource_info";

defineOptions({ name: "KubeNetwork" });
const config = { ...resourceInfoTable, filters: {"category": 4} };
</script>
