<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { deliveryInfoTable } from "../../../components/resources/resource_info";

defineOptions({ name: "KubeGitops" });
const config = { ...deliveryInfoTable, filters: {delivery_view: "gitops"} };
</script>
