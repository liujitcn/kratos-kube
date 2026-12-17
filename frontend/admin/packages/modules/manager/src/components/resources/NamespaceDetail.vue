<template>
  <div v-loading="loading">
    <div class="no-card kube-inline-table">
      <ProTable row-key="rowKey" :data="keyedRows(items, 'api_group', 'kind')" :pagination="false" :tool-button="false" :columns="[
      { prop: 'api_group', label: t('manager.kube.field.api_group') },
      { prop: 'kind', label: t('manager.kube.field.kind') },
      { prop: 'count', label: t('manager.kube.field.resource_count') }
    ]" />
    </div>
  </div>
  <div class="detail-table kube-detail-table"><KubeTable :config="config" /></div>
</template>
<script setup lang="ts">
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import { computed, onMounted, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { resourceInfoService } from '../../api/manager/admin/v1/resource_info';
import type { ResourceKindCount } from '../../rpc/manager/admin/v1/resource_info';
import KubeTable from './KubeTable.vue';
import { resourceInfoTable } from './resource_info';
import { keyedRows } from '../shared/table-rows';
import type { Row } from '../shared/types';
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
