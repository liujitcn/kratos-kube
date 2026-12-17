<template>
  <div class="no-card kube-inline-table">
    <ProTable row-key="resource" :data="rows" :pagination="false" :tool-button="false" :columns="[
      { prop: 'resource', label: t('manager.kube.field.kind') },
      { prop: 'allocatable', label: t('manager.kube.node.allocatable') },
      { prop: 'requested', label: t('manager.kube.node.requested') },
      { prop: 'limit', label: t('manager.kube.node.limit') },
      { prop: 'used', label: t('manager.kube.node.used') }
    ]" />
  </div>
  <el-descriptions direction="horizontal" :column="2" border>
    <el-descriptions-item :label="t('manager.kube.field.node_pod_capacity')">{{ summary.pod_count ?? '—' }}/{{ summary.pod_capacity ?? '—' }}</el-descriptions-item>
    <el-descriptions-item :label="t('manager.kube.field.schedulable')">{{ typeof summary.schedulable === 'boolean' ? t(`manager.kube.scheduling.${summary.schedulable}`) : '—' }}</el-descriptions-item>
  </el-descriptions>
</template>
<script setup lang="ts">
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import { computed } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
const props = defineProps<{ summary: Record<string, unknown> }>();
function quantity(key: string, divisor: number, unit: string) {
  const value = props.summary[key];
  return typeof value === 'number' ? `${Number((value / divisor).toFixed(2))} ${unit}` : '—';
}
const rows = computed(() => [
  { resource: 'CPU', allocatable: quantity('cpu_allocatable_millicores', 1000, 'cores'), requested: quantity('cpu_requested_millicores', 1000, 'cores'), limit: quantity('cpu_limit_millicores', 1000, 'cores'), used: quantity('cpu_used_millicores', 1000, 'cores') },
  { resource: t('manager.kube.node.memory'), allocatable: quantity('memory_allocatable_bytes', 2 ** 30, 'GiB'), requested: quantity('memory_requested_bytes', 2 ** 30, 'GiB'), limit: quantity('memory_limit_bytes', 2 ** 30, 'GiB'), used: quantity('memory_used_bytes', 2 ** 30, 'GiB') },
]);
</script>
