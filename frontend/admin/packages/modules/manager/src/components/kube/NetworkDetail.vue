<template>
  <el-descriptions :column="2" border>
    <el-descriptions-item v-for="key in ['service_type','service_name','gateway_class','address_type','ready_endpoints','endpoint_count','not_ready_endpoints','unknown_endpoints','terminating_endpoints','hosts','addresses']" v-show="summary[key] !== undefined" :key="key" :label="t(`manager.kube.field.${key}`)">
      {{ Array.isArray(summary[key]) ? summary[key].join(', ') : (summary[key] ?? '—') }}
    </el-descriptions-item>
  </el-descriptions>
  <el-table v-if="ports.length" :data="ports" border class="section">
    <el-table-column prop="name" :label="t('manager.kube.field.name')" />
    <el-table-column prop="port" :label="t('manager.kube.field.ports')" />
    <el-table-column prop="protocol" :label="t('manager.kube.network.protocol')" />
    <el-table-column v-if="row.kind === 'Service'" prop="target_port" :label="t('manager.kube.network.target_port')" />
  </el-table>
  <el-table v-if="row.kind === 'EndpointSlice'" :data="endpoints" border class="section">
    <el-table-column prop="name" :label="t('manager.kube.field.name')" />
    <el-table-column :label="t('manager.kube.field.addresses')"><template #default="{row: endpoint}">{{ endpoint.addresses?.join(', ') }}</template></el-table-column>
    <el-table-column prop="status" :label="t('manager.kube.field.status')" />
  </el-table>
  <el-table v-if="row.kind === 'Gateway'" :data="listeners" border class="section">
    <el-table-column prop="name" :label="t('manager.kube.field.name')" />
    <el-table-column prop="host" :label="t('manager.kube.field.hosts')" />
    <el-table-column prop="port" :label="t('manager.kube.field.ports')" />
    <el-table-column prop="protocol" :label="t('manager.kube.network.protocol')" />
    <el-table-column prop="attached_routes" :label="t('manager.kube.network.attached_routes')" />
  </el-table>
  <div v-if="row.kind === 'Service'" class="detail-table section"><KubeTable :config="endpointConfig" /></div>
</template>
<script setup lang="ts">
import { computed } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import KubeTable from './KubeTable.vue';
import { resourceInfoTable } from './resource_info';
import type { Row } from './types';
const props = defineProps<{ row: Row; summary: Record<string, unknown> }>();
const ports = computed(() => Array.isArray(props.summary.ports) ? props.summary.ports : []);
const endpoints = computed(() => Array.isArray(props.summary.endpoints) ? props.summary.endpoints : []);
const listeners = computed(() => Array.isArray(props.summary.listeners) ? props.summary.listeners : []);
const endpointConfig = computed(() => ({ ...resourceInfoTable, detailComponent: undefined, filters: { cluster_id: String(props.row.cluster_id), related_uid: String(props.row.uid), kind: 'EndpointSlice' }, search: ['keyword'] }));
</script>
<style scoped>
.section { margin-top: 16px; }
.detail-table { height: 420px; }
</style>
