<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/kube/KubeTable.vue";
import { operationRecordTable } from "../../../components/kube/operation_record";

defineOptions({ name: "KubeAudit" });
const config = { ...operationRecordTable, filters: {} };
</script>
