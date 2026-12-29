<template>
  <ProDrawer
    v-model="visible"
    :title="label('release')"
    :size="850"
    class="kube-detail-drawer"
    append-to-body
    destroy-on-close
    :close-on-click-modal="false"
    :close-on-press-escape="!running"
    :show-close="!running"
  >
    <el-alert v-if="deployment?.auto_upgrade?.policy?.enabled" :title="label('auto_pause_hint')" type="warning" :closable="false" />
    <el-form class="kube-field-form" label-position="right" label-width="var(--kube-label-width)" :disabled="running || Boolean(result)">
      <el-form-item v-if="!deployment || clusters.some(item => item.id === request.cluster_id && item.name)" :label="label('cluster')"><el-select v-model="request.cluster_id" :disabled="Boolean(deployment)" filterable style="width:100%"><el-option v-for="item in clusters.filter(row => row.name)" :key="item.id" :label="item.name" :value="item.id" /></el-select></el-form-item>
      <el-form-item :label="label('namespace')"><el-select v-model="request.namespace" :disabled="Boolean(deployment)" filterable style="width:100%"><el-option v-for="item in namespaces" :key="item" :label="item" :value="item" /></el-select></el-form-item>
      <el-form-item :label="label('action')"><el-select v-model="request.action" style="width:100%"><el-option v-for="item in actions" :key="item" :label="label(item)" :value="item" /></el-select></el-form-item>
      <el-form-item v-if="request.action !== 'uninstall'" :label="label('version')"><el-select v-model="request.version_id" style="width:100%"><el-option v-for="item in versions.filter(row => row.status === 2)" :key="item.id" :label="item.version" :value="item.id" /></el-select></el-form-item>
    </el-form>
    <el-alert v-if="result || preview" :type="(result || preview)?.status === 3 ? 'success' : 'warning'" :title="statusMessage" :closable="false" />
    <div v-if="result || preview" class="kube-inline-table">
      <ApplicationReleaseItems :items="(result || preview)?.items || []" />
    </div>
    <template #footer><el-button :icon="Close" :disabled="running" @click="visible=false">{{ t('common.action.close') }}</el-button><el-button v-if="!result" :icon="View" :loading="running" :disabled="!valid" @click="loadPreview">{{ label('preview') }}</el-button><el-button v-if="!result" type="primary" :icon="Promotion" :loading="running" :disabled="preview?.status !== 3" @click="execute()">{{ label('confirm_release') }}</el-button><el-button v-if="result?.status === 2" :icon="Refresh" :loading="running" @click="execute(true)">{{ label('recheck_release') }}</el-button></template>
  </ProDrawer>
</template>
<script setup lang="ts">
import ApplicationReleaseItems from './ApplicationReleaseItems.vue';
import ProDrawer from '@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue';
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { ElMessageBox } from 'element-plus';
import { Close, Promotion, Refresh, View } from '@element-plus/icons-vue';
import { t } from '@liujitcn/kratos-admin-core';
import { generateUUID } from '@liujitcn/kratos-admin-core/utils';
import { clusterServiceService as api } from '../../api/manager/admin/v1/cluster_service';
import { resourceInfoService } from '../../api/manager/admin/v1/resource_info';
import type { ClusterInfoOption } from '../../rpc/manager/admin/v1/cluster_info';
import type { ClusterServiceDeployment, ClusterServiceReleaseRequest, ClusterServiceReleaseResult, ClusterServiceVersion } from '../../rpc/manager/admin/v1/cluster_service';
const props = defineProps<{ applicationId: string; clusters: ClusterInfoOption[]; versions: ClusterServiceVersion[]; deployment?: ClusterServiceDeployment }>();
const visible = defineModel<boolean>({ required: true });
const emit = defineEmits<{ released: [] }>();
const label = (key: string) => t(`manager.kube.application.${key}`);
const actions = computed(() => props.deployment ? (props.deployment.current_version_id ? ['upgrade','rollback','uninstall'] : ['deploy','uninstall']) : ['deploy']);
const request = reactive<ClusterServiceReleaseRequest>({ cluster_service_id: props.applicationId, cluster_id: props.deployment?.cluster_id ?? '', namespace: props.deployment?.namespace ?? '', version_id: '', action: actions.value[0] ?? 'deploy', operation_key: '', expected_plan_digest: '', auto_upgrade: undefined });
const namespaces = ref<string[]>([]);
const preview = ref<ClusterServiceReleaseResult>();
const result = ref<ClusterServiceReleaseResult>();
const running = ref(false);
const statusMessage = computed(() => {
  if (result.value?.status === 2) return label('deployment_status_2');
  if (result.value?.status === 6) return label('deployment_status_5');
  return (result.value ?? preview.value)?.message || label('preview_ready');
});
const valid = computed(() => Boolean(request.cluster_id && request.namespace && (request.action === 'uninstall' || request.version_id)));
watch(() => request.cluster_id, async (id, old) => { if (old) request.namespace = ''; await loadNamespaces(id); });
watch(() => [request.cluster_id,request.namespace,request.action,request.version_id], () => { preview.value = undefined; request.operation_key = ''; });
onMounted(() => loadNamespaces(request.cluster_id));
async function loadNamespaces(id: string) { namespaces.value = []; if (id) namespaces.value = (await resourceInfoService.OptionResourceNamespace({ cluster_id: id, tenant_id: '', project_id: '' })).items ?? []; }
async function loadPreview() { running.value = true; try { preview.value = await api.PreviewClusterServiceRelease({ ...request, version_id: request.action === 'uninstall' ? '' : request.version_id }); } finally { running.value = false; } }
watch([visible, result], ([open, response], _, onCleanup) => {
  if (!open || response?.status !== 2) return;
  const timer = setTimeout(() => { void execute(true); }, 3000);
  onCleanup(() => clearTimeout(timer));
});

// 查询复用首次确认的请求和操作标识，关闭抽屉只停止查询，后台继续完成发布。
async function execute(recheck = false) {
  if (running.value || !preview.value || preview.value.status !== 3 || !visible.value) return;
  running.value = true;
  try {
    if (!recheck) await ElMessageBox.confirm(label('release_confirm_warning'), label('confirm_release'), { type: 'warning' });
    if (!request.operation_key) request.operation_key = generateUUID();
    const response = await api.RunClusterServiceRelease({
      ...request,
      version_id: request.action === 'uninstall' ? '' : request.version_id,
      expected_plan_digest: preview.value.plan_digest,
    });
    result.value = response;
    if (!recheck || response.status !== 2) emit('released');
  } catch (error) {
    // 请求拦截器已显示错误，自动查询失败后保留原操作，允许手工重新核对。
    if (!recheck) throw error;
  } finally {
    running.value = false;
  }
}
</script>
