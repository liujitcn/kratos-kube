<template>
  <div class="log-controls">
    <el-select v-if="row.kind !== 'Pod'" v-model="podId" :disabled="loading" :placeholder="t('manager.kube.node.select_pod')" filterable remote :remote-method="loadPods" :loading="podsLoading" @change="selectPod">
      <el-option v-for="pod in pods" :key="pod.id" :value="pod.id" :label="`${pod.namespace}/${pod.name}`" />
    </el-select>
    <el-select v-model="container" :disabled="!podId || loading" :placeholder="t('manager.kube.container')" @change="loadLogs">
      <el-option v-for="name in containers" :key="name" :value="name" :label="name" />
    </el-select>
    <el-select v-model="previous" :disabled="!podId || loading" @change="loadLogs">
      <el-option :value="false" :label="t('manager.kube.current_logs')" />
      <el-option :value="true" :label="t('manager.kube.previous_logs')" />
    </el-select>
    <el-button :icon="Refresh" :disabled="!podId" :loading="loading" @click="loadLogs">{{ t('manager.kube.refresh') }}</el-button>
  </div>
  <el-alert v-if="truncated" :title="t('manager.kube.logs_truncated')" type="warning" :closable="false" />
  <div v-loading="loading">
    <el-alert v-if="failed" :title="t('common.message.system_error')" type="error" :closable="false" show-icon />
    <pre v-else-if="text.trim()" class="logs">{{ text }}</pre>
    <el-empty v-else-if="!loading" :image-size="64" />
  </div>
</template>
<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Refresh } from '@element-plus/icons-vue';
import { t } from '@liujitcn/kratos-admin-core';
import { resourceInfoService } from '../../api/manager/admin/v1/resource_info';
import type { ResourceInfo } from '../../rpc/manager/admin/v1/resource_info';
import { pageRequest, type Row } from '../shared/types';

const props = defineProps<{ row: Row }>();
const podId = ref(props.row.kind === 'Pod' ? props.row.id : '');
const pods = ref<ResourceInfo[]>([]);
const podsLoading = ref(false);
const container = ref('');
const previous = ref(false);
const containers = ref<string[]>([]);
const text = ref('');
const loading = ref(false);
const failed = ref(false);
const truncated = ref(false);
let searchRevision = 0;

async function loadPods(keyword = '') {
  const revision = ++searchRevision;
  podsLoading.value = true;
  try {
    const response = await resourceInfoService.PageResourceInfo(pageRequest({ cluster_id: String(props.row.cluster_id), related_uid: String(props.row.uid), kind: 'Pod', keyword, page_size: 50 }));
    if (revision === searchRevision) pods.value = response.resource_infos ?? [];
  } finally {
    if (revision === searchRevision) podsLoading.value = false;
  }
}
async function selectPod() {
  container.value = '';
  previous.value = false;
  containers.value = [];
  text.value = '';
  truncated.value = false;
  await loadLogs();
}
async function loadLogs() {
  if (!podId.value || loading.value) return;
  loading.value = true;
  failed.value = false;
  text.value = '';
  truncated.value = false;
  try {
    const result = await resourceInfoService.ReadPodLog({ id: podId.value, container: container.value, previous: previous.value });
    containers.value = result.containers;
    container.value = result.container;
    text.value = result.text;
    truncated.value = result.truncated;
  } catch {
    failed.value = true;
  } finally { loading.value = false; }
}
onMounted(() => props.row.kind === 'Pod' ? loadLogs() : loadPods());
</script>
<style scoped>
.log-controls { display: flex; gap: 12px; margin-bottom: 12px; }
.log-controls .el-select { width: 280px; }
.logs { white-space: pre-wrap; overflow: auto; height: 420px; border: 1px solid var(--el-border-color); padding: 12px; font-family: monospace; }
</style>
