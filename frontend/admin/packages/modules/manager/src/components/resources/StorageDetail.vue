<template>
  <el-descriptions v-if="keys.length" direction="horizontal" :column="2" border>
    <el-descriptions-item v-for="key in keys" :key="key" :label="t(`manager.kube.field.${key}`)">{{ display(key) }}</el-descriptions-item>
  </el-descriptions>
  <el-empty v-else-if="row.kind === 'StorageClass'" :image-size="64" />
  <MetricTrend v-if="row.kind === 'PersistentVolumeClaim'" :cluster-id="String(row.cluster_id)" :resource-id="row.id" />
  <div v-if="row.kind !== 'StorageClass'" class="detail-table kube-detail-table"><KubeTable :config="relatedConfig" /></div>
</template>
<script setup lang="ts">
import { computed } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import MetricTrend from '../monitoring/MetricTrend.vue';
import KubeTable from './KubeTable.vue';
import { resourceInfoTable } from './resource_info';
import type { Row } from '../shared/types';
const props = defineProps<{row: Row; summary: Record<string, unknown>}>();
const keys = computed(() => ['phase', 'storage_class', 'volume_name', 'binding_status', 'claim_namespace', 'claim_name', 'requested_bytes', 'capacity_bytes', 'access_modes', 'allow_expansion', 'reclaim_policy', 'volume_binding_mode', 'provisioner'].filter(key => props.summary[key] !== undefined));
const relatedConfig = computed(() => ({ ...resourceInfoTable, detailComponent: undefined, filters: { cluster_id: String(props.row.cluster_id), related_uid: String(props.row.uid), kind: props.row.kind === 'PersistentVolumeClaim' ? 'PersistentVolume' : 'PersistentVolumeClaim' } }));
function display(key: string) {
  const value = props.summary[key];
  if (typeof value === 'number' && key.endsWith('_bytes')) return `${Number((value / 2 ** 30).toFixed(2))} GiB`;
  if (key === 'allow_expansion' && typeof value === 'boolean') return t(`manager.kube.expansion.${value}`);
  return Array.isArray(value) ? value.join(', ') : (value ?? '—');
}
</script>
<style scoped>
.detail-table { margin-top: 16px; height: 420px; }
</style>
