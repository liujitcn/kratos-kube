<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/kube/KubeTable.vue";
import { resourceInfoTable } from "../../../components/kube/resource_info";

defineOptions({ name: "KubeWorkloads" });
const config = { ...resourceInfoTable, filters: { category: 3 }, manifestAction: { key: "kube:operation:manifest", label: "manager.kube.create_resource" } };
</script>
