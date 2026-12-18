<template>
  <KubeTable :config="issueTable" />
</template>

<script setup lang="ts">
import KubeTable from "../../components/resources/KubeTable.vue";
import { issueTable } from "../../components/issues/issue";

defineOptions({ name: "Issues" });
</script>
