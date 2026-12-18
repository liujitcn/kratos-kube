<template>
  <section v-loading="loading" class="cluster-detail">
    <el-space class="cluster-title" wrap>
      <h2>{{ row.name }}</h2>
      <el-tag>{{ enumLabel('cluster_info', 'connection_status', overview?.connection_status ?? runtime?.connection_status ?? 1) }}</el-tag>
      <el-tag>{{ enumLabel('cluster_info', 'health_status', overview?.health_status ?? runtime?.health_status ?? 7) }}</el-tag>
    </el-space>
    <el-tabs v-model="active">
      <el-tab-pane name="overview" :label="t('manager.kube.tab.overview')">
        <div class="cluster-metrics">
          <el-card v-for="item in metrics" :key="item.title" shadow="never" class="admin-page-card">
            <div class="metric-label">{{ t(`manager.kube.field.${item.title}`) }}</div>
            <strong>{{ item.value }}</strong>
          </el-card>
        </div>
        <el-descriptions direction="horizontal" :column="2" border>
          <el-descriptions-item v-if="row.credential_name" :label="t('manager.kube.field.credential_name')">{{ row.credential_name }}</el-descriptions-item>
          <el-descriptions-item v-for="field in configFields" :key="field" :label="t(`manager.kube.field.${field}`)">{{ enumLabel('cluster_info', field, row[field]) ?? (row[field] || '—') }}</el-descriptions-item>
          <el-descriptions-item v-for="field in statusFields" :key="field" :label="t(`manager.kube.field.${field}`)">{{ displayValue(runtime?.[field], field) }}</el-descriptions-item>
          <el-descriptions-item :label="t('manager.kube.field.capabilities')" :span="2">
            <el-space v-if="Object.keys(capabilities).length" wrap>
              <el-tag v-for="(value, key) in capabilities" :key="key" :type="value === 'available' ? 'success' : 'info'">{{ capabilityNames[String(key)] || key }} · {{ t(`manager.kube.capability.${value}`) }}</el-tag>
            </el-space>
            <span v-else>—</span>
          </el-descriptions-item>
        </el-descriptions>
        <el-card v-if="Number(row.status) === 1" shadow="never" class="cluster-trend admin-page-card">
          <template #header>{{ t('manager.kube.tab.metrics') }}</template>
          <MetricTrend v-if="active === 'overview'" :cluster-id="row.id" />
        </el-card>
      </el-tab-pane>
      <el-tab-pane v-for="item in tabs" :key="item.name" :name="item.name" :label="t(`manager.kube.tab.${item.label}`)" class="cluster-table" lazy>
        <KubeTable v-if="active === item.name" :config="item.config" />
      </el-tab-pane>
    </el-tabs>
  </section>
</template>

<script setup lang="ts">
import { displayValue } from '../shared/display-fields';
import { computed, onMounted, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import type { ClusterOverview } from '../../rpc/manager/app/v1/cluster_info';
import type { ClusterStatus } from '../../rpc/manager/admin/v1/cluster_status';
import { clusterInfoService } from '../../api/manager/admin/v1/cluster_info';
import { clusterStatusService } from '../../api/manager/admin/v1/cluster_status';
import { resourceInfoTable } from '../resources/resource_info';
import { nodeInfoTable } from './node_info';
import { resourceCollectionTable } from './resource_collection';
import { clusterDataSourceTable } from './cluster_data_source';
import { alertRecordTable } from '../alerts/alert_record';
import { resourceEventTable } from '../resources/resource_event';
import { resourceChangeTable } from '../resources/resource_change';
import { pageRequest, type Row } from '../shared/types';
import { enumLabel } from '../shared/enums';
import KubeTable from '../resources/KubeTable.vue';
import MetricTrend from '../monitoring/MetricTrend.vue';

const props = defineProps<{ row: Row }>();
const active = ref('overview');
const loading = ref(false);
const overview = ref<ClusterOverview>();
const runtime = ref<ClusterStatus>();
const configFields = ['name', 'code', 'environment', 'region', 'auth_type', 'api_server', 'status'];
const statusFields = ['kube_version', 'platform', 'last_checked_at', 'last_connected_at', 'last_synced_at', 'error_message'] as const;
const capabilityNames: Record<string, string> = { api_server: 'Kubernetes API', metrics_api: 'Metrics API', 'argoproj.io': 'Argo CD', 'kustomize.toolkit.fluxcd.io': 'Flux Kustomize', 'helm.toolkit.fluxcd.io': 'Flux Helm' };
const capabilities = computed<Record<string, string>>(() => {
  try { return JSON.parse(runtime.value?.capabilities || '{}') ?? {}; } catch { return {}; }
});
const metrics = computed(() => [
  { title: 'node_ready', value: overview.value?.node_count == null ? '—' : `${overview.value.ready_node_count ?? 0}/${overview.value.node_count}` },
  { title: 'pod_count', value: overview.value?.pod_count ?? '—' },
  { title: 'namespace_count', value: overview.value?.namespace_count ?? '—' },
  { title: 'active_alert_count', value: overview.value?.active_alert_count ?? '—' },
  { title: 'collection_coverage', value: overview.value?.collection_total_count == null ? '—' : `${overview.value.collection_synced_count ?? 0}/${overview.value.collection_total_count}` },
]);
const tabs = computed(() => {
  const cluster_id = props.row.id;
  const resources = (category: number) => ({ ...resourceInfoTable, filters: { cluster_id, category }, search: ['keyword', 'namespace', 'kind'] });
  return [
    { name: 'workloads', label: 'workloads', config: resources(3) },
    { name: 'nodes', label: 'nodes', config: { ...nodeInfoTable, filters: { cluster_id, category: 2 } } },
    { name: 'namespaces', label: 'namespaces', config: resources(1) },
    { name: 'network', label: 'network', config: resources(4) },
    { name: 'storage', label: 'storage', config: resources(5) },
    { name: 'config', label: 'config', config: resources(6) },
    { name: 'collection', label: 'resource_collection', config: { ...resourceCollectionTable, filters: { cluster_id } } },
    { name: 'datasources', label: 'cluster_data_source', config: { ...clusterDataSourceTable, edit: undefined, filters: { cluster_id } } },
    { name: 'alerts', label: 'alert_record', config: { ...alertRecordTable, filters: { cluster_id, status: 2 } } },
    { name: 'events', label: 'events', config: { ...resourceEventTable, filters: { cluster_id } } },
    { name: 'changes', label: 'changes', config: { ...resourceChangeTable, filters: { cluster_id } } },
  ];
});
async function load() {
  loading.value = true;
  try {
    const [result, status] = await Promise.all([
      clusterInfoService.ListClusterOverview({ cluster_id: props.row.id }),
      clusterStatusService.PageClusterStatus(pageRequest({ cluster_id: props.row.id, page_size: 1 })),
    ]);
    overview.value = result.clusters?.[0];
    runtime.value = status.cluster_statuses?.[0];
  } finally { loading.value = false; }
}
onMounted(load);
</script>

<style scoped>
.cluster-detail { display: flex; flex-direction: column; height: 100%; }
.cluster-detail > .el-tabs { flex: 1 0 auto; }
.cluster-title h2 { margin: 0; font-size: 20px; }
.cluster-metrics { display: grid; grid-template-columns: repeat(auto-fit, minmax(126px, 1fr)); gap: 12px; margin-bottom: 16px; }
.metric-label { color: var(--el-text-color-secondary); margin-bottom: 8px; }
.cluster-metrics strong { font-size: 24px; font-variant-numeric: tabular-nums; }
.cluster-trend { margin-top: 16px; }
.cluster-table { height: 100%; }
</style>
