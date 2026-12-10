<template>
  <el-table :data="items" v-loading="loading" border>
    <el-table-column prop="api_group" :label="t('manager.kube.field.api_group')" />
    <el-table-column prop="kind" :label="t('manager.kube.field.kind')" />
    <el-table-column prop="count" :label="t('manager.kube.field.resource_count')" />
  </el-table>
  <div class="detail-table"><KubeTable :config="config" /></div>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { resourceInfoService } from '../../api/manager/admin/v1/resource_info';
import type { ResourceKindCount } from '../../rpc/manager/admin/v1/resource_info';
import KubeTable from './KubeTable.vue';
import { resourceInfoTable } from './resource_info';
import type { Row } from './types';
const props = defineProps<{ row: Row }>();
const items = ref<ResourceKindCount[]>([]);
const loading = ref(false);
const config = computed(() => ({ ...resourceInfoTable, detailComponent: undefined, filters: { cluster_id: String(props.row.cluster_id), namespace: String(props.row.name) }, search: ['keyword', 'kind'] }));
async function load() {
  loading.value = true;
  try {
    const response = await resourceInfoService.GetNamespaceStatistics({ id: props.row.id });
    items.value = response.items ?? [];
  } finally { loading.value = false; }
}
onMounted(load);
</script>
<style scoped>
.detail-table { margin-top: 16px; height: 460px; }
</style>
