<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/kube/KubeTable.vue";
import { deliveryInfoTable } from "../../../components/kube/resource_info";

defineOptions({ name: "KubeHelm" });
const config = { ...deliveryInfoTable, filters: {delivery_view: "helm"} };
</script>
