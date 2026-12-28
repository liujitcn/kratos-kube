<template>
  <el-tabs v-model="active">
    <el-tab-pane :label="t('manager.kube.tab.overview')" name="overview">
      <el-descriptions direction="horizontal" :column="2" border>
        <el-descriptions-item v-if="scope.label(row)" :label="scope.scopeLabel.value">{{ scope.label(row) }}</el-descriptions-item>
        <el-descriptions-item v-for="key in ['name','kind','namespace','health_status','health_reason','observed_at']" :key="key" :label="t(`manager.kube.field.${key}`)">{{ enumLabel('resource_info', key, row[key]) ?? displayValue(row[key], key) }}</el-descriptions-item>
        <el-descriptions-item v-for="(value, key) in overviewSummary" :key="key" :label="t(`manager.kube.field.${key}`)">{{ displayValue(value, String(key)) }}</el-descriptions-item>
      </el-descriptions>
    </el-tab-pane>
    <el-tab-pane v-if="(row.kind === 'Namespace' && row.api_group === '')" :label="t('manager.kube.tab.namespace_statistics')" name="namespace" lazy>
      <NamespaceDetail v-if="active === 'namespace'" :row="row" />
    </el-tab-pane>
    <el-tab-pane v-if="(row.kind === 'Node' && row.api_group === '')" :label="t('manager.kube.tab.node_capacity')" name="capacity" lazy>
      <NodeCapacity :summary="summary" />
    </el-tab-pane>
    <el-tab-pane v-if="(row.kind === 'Node' && row.api_group === '') || (isWorkload && row.kind !== 'Pod')" :label="t('manager.kube.tab.pods')" name="pods" lazy>
      <div v-if="active === 'pods'" class="detail-table kube-detail-table"><KubeTable :config="podConfig" /></div>
    </el-tab-pane>
    <el-tab-pane v-if="(row.kind === 'Node' && row.api_group === '')" :label="t('manager.kube.tab.node_conditions')" name="conditions" lazy>
      <div class="no-card kube-inline-table">
        <ProTable row-key="type" :data="conditions" :pagination="false" :tool-button="false" :columns="[
          { prop: 'type', label: t('manager.kube.field.kind') },
          { prop: 'status', label: t('manager.kube.field.status') },
          { prop: 'reason', label: t('manager.kube.field.health_reason') }
        ]" />
      </div>
    </el-tab-pane>
    <el-tab-pane v-if="(row.kind === 'Node' && row.api_group === '')" :label="t('manager.kube.tab.node_taints')" name="taints" lazy>
      <div class="no-card kube-inline-table">
        <ProTable row-key="rowKey" :data="keyedRows(taints, 'key', 'effect')" :pagination="false" :tool-button="false" :columns="[
          { prop: 'key', label: t('manager.kube.node.key') },
          { prop: 'value', label: t('manager.kube.node.value') },
          { prop: 'effect', label: t('manager.kube.node.effect') }
        ]" />
      </div>
    </el-tab-pane>
    <el-tab-pane v-if="Number(row.category) === 4" :label="t('manager.kube.tab.network_detail')" name="network" lazy>
      <NetworkDetail v-if="active === 'network'" :row="row" :summary="summary" />
    </el-tab-pane>
    <el-tab-pane v-if="Number(row.category) === 5" :label="t('manager.kube.tab.storage_detail')" name="storage" lazy>
      <StorageDetail v-if="active === 'storage'" :row="row" :summary="summary" />
    </el-tab-pane>
    <el-tab-pane v-if="Number(row.category) === 6 && !row.removed_at" :label="t('manager.kube.tab.config_keys')" name="keys" lazy>
      <ResourceManifest v-if="active === 'keys'" :row="row" mode="keys" />
    </el-tab-pane>
    <el-tab-pane v-if="(row.kind === 'CustomResourceDefinition' && row.api_group === 'apiextensions.k8s.io') && !row.removed_at" :label="t('manager.kube.tab.crd_instances')" name="instances" lazy>
      <ResourceManifest v-if="active === 'instances'" :row="row" mode="instances" />
    </el-tab-pane>
    <el-tab-pane v-if="(row.kind === 'CustomResourceDefinition' && row.api_group === 'apiextensions.k8s.io') && !row.removed_at" :label="t('manager.kube.tab.crd_schema')" name="schema" lazy>
      <ResourceManifest v-if="active === 'schema'" :row="row" mode="schema" />
    </el-tab-pane>
    <el-tab-pane v-if="isHelm && !row.removed_at" label="Values" name="helmValues" lazy>
      <ResourceManifest v-if="active === 'helmValues'" :row="row" mode="helm-values" />
    </el-tab-pane>
    <el-tab-pane v-if="!row.removed_at" :label="isHelm ? 'Manifest' : 'YAML'" name="yaml" lazy>
      <ResourceManifest v-if="active === 'yaml'" :row="row" mode="yaml" />
    </el-tab-pane>
    <el-tab-pane v-if="BUTTONS['kube:operation:workload'] && supportsOperation" :label="t('manager.kube.workload_operations')" name="operations" lazy>
      <el-alert v-if="operationRecord" :type="Number(operationRecord.status) === 3 ? 'success' : 'warning'" :title="operationRecord.error_message || t('manager.kube.operation_accepted')" :closable="false" />
      <el-space wrap class="operation-controls">
        <el-button type="warning" :icon="Refresh" :disabled="operationRunning" @click="operate('restart')">{{ t('manager.kube.operation_restart') }}</el-button>
        <template v-if="row.kind !== 'DaemonSet'"><el-input-number v-model="replicas" :min="0" :max="2147483647" :precision="0" /><el-button type="primary" :icon="DataAnalysis" :disabled="operationRunning" @click="operate('scale')">{{ t('manager.kube.operation_scale') }}</el-button></template>
      </el-space>
    </el-tab-pane>
    <el-tab-pane v-if="deliveryResource" :label="t(isGitOps ? 'manager.kube.tab.sync_history' : 'manager.kube.tab.version_history')" name="deliveryHistory" lazy>
      <div v-if="Array.isArray(summary.version_history)" class="no-card kube-inline-table">
        <ProTable row-key="rowKey" :data="keyedRows(summary.version_history, 'version', 'created_at')" :pagination="false" :tool-button="false" :columns="[
          { prop: 'version', label: t('manager.kube.field.revision') },
          { prop: 'status', label: t('manager.kube.field.status') },
          { prop: 'created_at', label: t('manager.kube.field.created_at'), render: ({ row }) => displayTime(row.created_at) }
        ]" />
      </div>
      <el-empty v-else :description="t('manager.kube.delivery_unobserved')" />
    </el-tab-pane>
    <el-tab-pane v-if="isGitOps" :label="t('manager.kube.tab.drift')" name="drift" lazy>
      <div v-if="Array.isArray(summary.drifted_resources)" class="no-card kube-inline-table">
        <ProTable row-key="rowKey" :data="keyedRows(summary.drifted_resources, 'group', 'kind', 'namespace', 'name')" :pagination="false" :tool-button="false" :columns="[
          { prop: 'group', label: t('manager.kube.field.api_group') },
          { prop: 'kind', label: t('manager.kube.field.kind') },
          { prop: 'namespace', label: t('manager.kube.field.namespace') },
          { prop: 'name', label: t('manager.kube.field.name') },
          { prop: 'status', label: t('manager.kube.field.status') }
        ]" />
      </div>
      <el-empty v-else :description="t('manager.kube.delivery_unobserved')" />
    </el-tab-pane>
    <el-tab-pane :label="t('manager.kube.tab.related')" name="related" lazy>
      <div v-if="active === 'related'" class="detail-table kube-detail-table"><KubeTable :config="relatedConfig" /></div>
    </el-tab-pane>
    <el-tab-pane :label="t('manager.kube.tab.events')" name="events" lazy>
      <div v-if="active === 'events'" class="detail-table kube-detail-table"><KubeTable :config="eventConfig" /></div>
    </el-tab-pane>
    <el-tab-pane :label="t('manager.kube.tab.changes')" name="changes" lazy>
      <div v-if="active === 'changes'" class="detail-table kube-detail-table"><KubeTable :config="changeConfig" /></div>
    </el-tab-pane>
    <el-tab-pane :label="t('manager.kube.tab.alert_record')" name="alerts" lazy>
      <div v-if="active === 'alerts'" class="detail-table kube-detail-table"><KubeTable :config="alertConfig" /></div>
    </el-tab-pane>
    <el-tab-pane v-if="isWorkload || (row.kind === 'Node' && row.api_group === '')" :label="t('manager.kube.tab.metrics')" name="metrics" lazy>
      <MetricTrend v-if="active === 'metrics'" :cluster-id="String(row.cluster_id)" :resource-id="row.id" />
    </el-tab-pane>
    <el-tab-pane v-if="isWorkload && BUTTONS['kube:resource-info:logs'] && !row.removed_at" :label="t('manager.kube.tab.logs')" name="logs" lazy>
      <ResourceLogs :row="row" />
    </el-tab-pane>
    <el-tab-pane v-if="BUTTONS['kube:assessment:run'] && !row.removed_at" :label="t('manager.kube.tab.diagnosis')" name="diagnosis" lazy>
      <el-alert v-if="diagnosticError" class="diagnosis-error" :title="diagnosticError" type="warning" :closable="false" />
      <div v-if="assessmentId" class="detail-table kube-detail-table diagnosis-table"><KubeTable :key="assessmentId" :config="diagnosisConfig" /></div>
    </el-tab-pane>
  </el-tabs>
</template>
<script setup lang="ts">
import { keyedRows } from '../shared/table-rows';
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import { computed, ref, watch } from 'vue';
import { ElMessageBox } from 'element-plus';
import { DataAnalysis, Refresh } from '@element-plus/icons-vue';
import { operationRecordService } from '../../api/manager/admin/v1/operation_record';
import type { OperationRecord } from '../../rpc/manager/admin/v1/operation_record';
import { AssessmentStatus } from '../../rpc/manager/common/v1/enums';
import { t } from '@liujitcn/kratos-admin-core';
import { generateUUID } from '@liujitcn/kratos-admin-core/utils';
import { useAuthButtons } from '@liujitcn/kratos-admin-core/auth';
import KubeTable from './KubeTable.vue';
import MetricTrend from '../monitoring/MetricTrend.vue';
import NodeCapacity from '../monitoring/NodeCapacity.vue';
import NamespaceDetail from './NamespaceDetail.vue';
import NetworkDetail from './NetworkDetail.vue';
import StorageDetail from './StorageDetail.vue';
import ResourceManifest from './ResourceManifest.vue';
import { resourceInfoTable } from './resource_info';
import { resourceEventTable } from './resource_event';
import { resourceChangeTable } from './resource_change';
import { alertRecordTable } from '../alerts/alert_record';
import { assessmentItemTable } from '../operations/assessment_item';
import { assessmentTaskService } from '../../api/manager/admin/v1/assessment_task';
import ResourceLogs from './ResourceLogs.vue';
import type { Row } from '../shared/types';
import { enumLabel } from '../shared/enums';
import { displayFields, displayTime, displayValue } from '../shared/display-fields';
import type { ClusterScope } from '../clusters/cluster-scope';
const props = defineProps<{ row: Row; scope: ClusterScope; initialTab?: string }>();
const { BUTTONS } = useAuthButtons();
const canDiagnose = computed(() => Boolean(BUTTONS.value['kube:assessment:run']) && !props.row.removed_at);
const active = ref(props.initialTab === 'diagnosis' && canDiagnose.value ? 'diagnosis' : 'overview');
const cluster = computed(() => String(props.row.cluster_id));
const uid = computed(() => String(props.row.uid));
const isWorkload = computed(() => Number(props.row.category) === 3);
const isGitOps = computed(() => ['argoproj.io/Application', 'kustomize.toolkit.fluxcd.io/Kustomization', 'helm.toolkit.fluxcd.io/HelmRelease'].includes(`${props.row.api_group}/${props.row.kind}`));
const isHelm = computed(() => props.row.api_group === 'helm.storage' && props.row.kind === 'HelmRelease');
const deliveryResource = computed(() => isGitOps.value || isHelm.value);
const summary = computed<Record<string, unknown>>(() => {
  try { return JSON.parse(String(props.row.summary || '{}')) ?? {}; } catch { return {}; }
});
const overviewSummary = computed(() => Object.fromEntries(Object.entries(displayFields(summary.value)).filter(([key]) => !['conditions', 'taints', 'ports', 'endpoints', 'listeners', 'version_history', 'drifted_resources'].includes(key))));
const conditions = computed(() => Array.isArray(summary.value.conditions) ? summary.value.conditions : []);
const taints = computed(() => Array.isArray(summary.value.taints) ? summary.value.taints : []);
const podConfig = computed(() => ({ ...resourceInfoTable, detailComponent: undefined, filters: { cluster_id: cluster.value, related_uid: uid.value, kind: 'Pod', category: 3 }, search: ['keyword', 'namespace'] }));
const supportsOperation = computed(() => !props.row.removed_at && props.row.api_group === 'apps' && ['Deployment','StatefulSet','DaemonSet'].includes(String(props.row.kind)));
const replicas = ref(Number(summary.value.desired_replicas ?? 1));
const operationRecord = ref<OperationRecord>();
const operationRunning = ref(false);
let pending: {key:string; action:'restart'|'scale'; count?:number} | undefined;
async function operate(action:'restart'|'scale') {
  const count = action === 'scale' ? replicas.value : undefined;
  if (!pending || pending.action !== action || pending.count !== count) {
    const target = [props.scope.label(props.row), props.row.namespace, props.row.name].filter(Boolean).join(' / ');
    await ElMessageBox.confirm(`${target}${count === undefined ? '' : ` → ${count}`}`, t(`manager.kube.operation_${action}`), {type:'warning'});
    pending = {key:generateUUID(), action, count};
  }
  operationRunning.value = true;
  try {
    operationRecord.value = await operationRecordService.RunWorkloadOperation({operation_key:pending.key, resource_id:props.row.id, expected_version:String(props.row.resource_version), action, replicas:count});
    pending = undefined;
  } finally {operationRunning.value = false;}
}
const relatedConfig = computed(() => ({ ...resourceInfoTable, detailComponent: undefined, filters: { cluster_id: cluster.value, related_uid: uid.value } }));
const eventConfig = computed(() => ({ ...resourceEventTable, filters: { cluster_id: cluster.value, resource_uid: uid.value } }));
const changeConfig = computed(() => ({ ...resourceChangeTable, filters: { cluster_id: cluster.value, resource_uid: uid.value } }));
const alertConfig = computed(() => ({ ...alertRecordTable, filters: { cluster_id: cluster.value, resource_uid: uid.value } }));
const assessmentId = ref('');
const diagnosticError = ref('');
const diagnosing = ref(false);
const diagnosedResourceId = ref('');
let diagnosisRequestId = 0;
const diagnosisConfig = computed(() => ({ ...assessmentItemTable, filters: { assessment_id: assessmentId.value } }));
/** 执行当前资源诊断，成功后展示明细，失败时仅保留可读错误提示。 */
async function diagnose() {
  if (diagnosing.value || !canDiagnose.value) return;
  const requestId = ++diagnosisRequestId;
  const resourceId = props.row.id;
  const clusterId = cluster.value;
  assessmentId.value = '';
  diagnosticError.value = '';
  diagnosing.value = true;
  try {
    const result = await assessmentTaskService.RunAssessment({cluster_id: clusterId, assessment_type: 2, target_version: '', resource_id: resourceId});
    if (requestId !== diagnosisRequestId || resourceId !== props.row.id) return;
    diagnosedResourceId.value = resourceId;
    if (Number(result.status) === AssessmentStatus.ASSESSMENT_STATUS_COMPLETED) assessmentId.value = result.id;
    else diagnosticError.value = result.error_message;
  } finally {
    if (requestId === diagnosisRequestId) diagnosing.value = false;
  }
}
watch(active, value => {
  if (value === 'diagnosis' && diagnosedResourceId.value !== props.row.id) void diagnose();
}, { immediate: true });
watch(() => props.row.id, () => {
  assessmentId.value = '';
  diagnosticError.value = '';
  diagnosedResourceId.value = '';
  if (active.value === 'diagnosis') void diagnose();
});
</script>
<style scoped>
.detail-table { height: 460px; }
.diagnosis-error { margin-bottom: 12px; }
.diagnosis-table { margin-top: 12px; }
.operation-controls { padding: 16px 0; }
</style>
