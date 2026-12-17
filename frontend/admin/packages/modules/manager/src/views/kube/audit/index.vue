<template>
  <KubeTable :config="config" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { operationRecordTable } from "../../../components/operations/operation_record";

defineOptions({ name: "KubeAudit" });
const config = { ...operationRecordTable, filters: {} };
</script>
