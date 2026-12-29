<template>
  <ProTable row-key="rowKey" :data="keyedRows(items, 'api_version', 'kind', 'name')" :pagination="false" :tool-button="false" :columns="[
    { prop: 'kind', label: t('manager.kube.application.kind') },
    { prop: 'name', label: t('manager.kube.field.name') },
    { prop: 'action', label: t('manager.kube.application.action') },
    { prop: 'status', label: t('manager.kube.application.status') },
    { prop: 'message', label: t('manager.kube.application.message'), minWidth: 160 }
  ]">
    <template #action="{ row }">{{ enumLabel('release_item', 'action', row.action) }}</template>
    <template #status="{ row }">
      <el-tag v-if="row.status === 'failed'" type="danger">{{ enumLabel('release_item', 'status', row.status) }}</el-tag>
      <template v-else>{{ enumLabel('release_item', 'status', row.status) }}</template>
    </template>
  </ProTable>
</template>

<script setup lang="ts">
import { t } from '@liujitcn/kratos-admin-core';
import ProTable from '@liujitcn/kratos-admin-core/components/ProTable';
import type { ClusterServiceReleaseItem } from '../../rpc/manager/admin/v1/cluster_service';
import { enumLabel } from '../shared/enums';
import { keyedRows } from '../shared/table-rows';

defineProps<{ items: ClusterServiceReleaseItem[] }>();
</script>
