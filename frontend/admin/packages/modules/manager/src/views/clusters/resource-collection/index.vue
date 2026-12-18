<template>
  <KubeTable :config="resourceCollectionTable" />
</template>

<script setup lang="ts">
import KubeTable from "../../../components/resources/KubeTable.vue";
import { resourceCollectionTable } from "../../../components/clusters/resource_collection";

defineOptions({ name: "KubeResourceCollection" });
</script>
