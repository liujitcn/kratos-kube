<template>
  <el-descriptions v-if="summaryFields.length" direction="horizontal" :column="2" border>
    <el-descriptions-item v-for="key in summaryFields" :key="key" :label="t(`manager.kube.field.${key}`)">
      {{ Array.isArray(summary[key]) ? summary[key].join(', ') : (summary[key] ?? '—') }}
    </el-descriptions-item>
  </el-descriptions>
  <el-empty v-if="!summaryFields.length && !ports.length && !['Service', 'EndpointSlice', 'Gateway'].includes(String(row.kind))" :image-size="64" />
  <div v-if="ports.length" class="no-card kube-inline-table section">
    <ProTable row-key="rowKey" :data="keyedRows(ports, 'name', 'port', 'protocol')" :pagination="false" :tool-button="false" :columns="[
      { prop: 'name', label: t('manager.kube.field.name') },
      { prop: 'port', label: t('manager.kube.field.ports') },
      { prop: 'protocol', label: t('manager.kube.network.protocol') },
      ...(row.kind === 'Service' ? [{ prop: 'target_port', label: t('manager.kube.network.target_port') }] : [])
    ]" />
  </div>
  <div v-if="row.kind === 'EndpointSlice'" class="no-card kube-inline-table section">
    <ProTable row-key="rowKey" :data="keyedRows(endpoints, 'name', 'addresses')" :pagination="false" :tool-button="false" :columns="[
      { prop: 'name', label: t('manager.kube.field.name') },
      { prop: 'addresses', label: t('manager.kube.field.addresses') },
      { prop: 'status', label: t('manager.kube.field.status') }
    ]">
      <template #addresses="{row: endpoint}">{{ endpoint.addresses?.join(', ') }}</template>
    </ProTable>
  </div>
  <div v-if="row.kind === 'Gateway'" class="no-card kube-inline-table section">
    <ProTable row-key="name" :data="listeners" :pagination="false" :tool-button="false" :columns="[
      { prop: 'name', label: t('manager.kube.field.name') },
      { prop: 'host', label: t('manager.kube.field.hosts') },
      { prop: 'port', label: t('manager.kube.field.ports') },
      { prop: 'protocol', label: t('manager.kube.network.protocol') },
      { prop: 'attached_routes', label: t('manager.kube.network.attached_routes') }
    ]" />
  </div>
  <div v-if="row.kind === 'Service'" class="detail-table kube-detail-table section"><KubeTable :config="endpointConfig" /></div>
</template>
<script setup lang="ts">
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import { computed } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import KubeTable from './KubeTable.vue';
import { resourceInfoTable } from './resource_info';
import { keyedRows } from '../shared/table-rows';
import type { Row } from '../shared/types';
const props = defineProps<{ row: Row; summary: Record<string, unknown> }>();
const summaryFields = computed(() => ['service_type','service_name','gateway_class','address_type','ready_endpoints','endpoint_count','not_ready_endpoints','unknown_endpoints','terminating_endpoints','hosts','addresses'].filter(key => props.summary[key] !== undefined));
const ports = computed(() => Array.isArray(props.summary.ports) ? props.summary.ports : []);
const endpoints = computed(() => Array.isArray(props.summary.endpoints) ? props.summary.endpoints : []);
const listeners = computed(() => Array.isArray(props.summary.listeners) ? props.summary.listeners : []);
const endpointConfig = computed(() => ({ ...resourceInfoTable, detailComponent: undefined, filters: { cluster_id: String(props.row.cluster_id), related_uid: String(props.row.uid), kind: 'EndpointSlice' }, search: ['keyword'] }));
</script>
<style scoped>
.section { margin-top: 16px; }
.detail-table { height: 420px; }
</style>
