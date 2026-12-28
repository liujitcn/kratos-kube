<template>
  <ProDrawer
    v-model="visible"
    :title="title"
    :size="720"
    class="kube-detail-drawer"
    append-to-body
    destroy-on-close
    :close-on-click-modal="false"
    :close-on-press-escape="!running"
    :show-close="!running"
  >
    <el-form class="kube-field-form" label-position="right" label-width="var(--kube-label-width)" :disabled="running || Boolean(result)">
      <el-form-item :label="t('manager.kube.field.cluster_id')" required>
        <el-select v-model="cluster" :loading="loading" filterable style="width:100%">
          <el-option v-for="item in clusters" :key="item.id" :label="item.name" :value="item.id" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('manager.kube.field.namespace')" required>
        <el-select v-model="namespace" :disabled="!cluster" filterable allow-create default-first-option style="width:100%">
          <el-option v-for="item in namespaces" :key="item" :label="item" :value="item" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('manager.kube.manifest_yaml')" required>
        <el-input v-model="manifest" type="textarea" :rows="12" maxlength="262144" spellcheck="false" />
      </el-form-item>
    </el-form>
    <el-alert v-if="result" :type="result.status === 3 ? 'success' : 'warning'" :closable="false" show-icon
      :title="enumLabel('operation_record', 'status', result.status) ?? String(result.status)" :description="result.error_message || result.name" />
    <template #footer>
      <el-button :icon="Close" :disabled="running" @click="visible = false">{{ result ? t('common.action.close') : t('common.action.cancel') }}</el-button>
      <el-button v-if="!result" type="primary" :icon="Check" :loading="running" :disabled="loading || !cluster || !namespace || !manifest" @click="submit">{{ title }}</el-button>
    </template>
  </ProDrawer>
</template>

<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import { ElMessageBox } from 'element-plus';
import { Check, Close } from '@element-plus/icons-vue';
import { t } from '@liujitcn/kratos-admin-core';
import { generateUUID } from '@liujitcn/kratos-admin-core/utils';
import { clusterInfoService } from '../../api/manager/admin/v1/cluster_info';
import { resourceInfoService } from '../../api/manager/admin/v1/resource_info';
import { operationRecordService } from '../../api/manager/admin/v1/operation_record';
import type { ClusterOverview } from '../../rpc/manager/app/v1/cluster_info';
import type { CreateManifestRequest, OperationRecord } from '../../rpc/manager/admin/v1/operation_record';
import { enumLabel } from '../shared/enums';
import ProDrawer from '@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue';

const visible = defineModel<boolean>({ required: true });
defineProps<{ title: string }>();
const emit = defineEmits<{ created: [] }>();
const cluster = ref('');
const namespace = ref('');
const namespaces = ref<string[]>([]);
const manifest = ref('');
const clusters = ref<ClusterOverview[]>([]);
const loading = ref(true);
const running = ref(false);
const result = ref<OperationRecord>();
let pending: CreateManifestRequest | undefined;

onMounted(async () => {
  try {
    const response = await clusterInfoService.ListClusterOverview({});
    clusters.value = response.clusters.filter(item => item.name);
  } finally { loading.value = false; }
});

watch(cluster, async (id, _, onCleanup) => {
  namespace.value = '';
  namespaces.value = [];
  if (!id) return;
  let cancelled = false;
  onCleanup(() => { cancelled = true; });
  const response = await resourceInfoService.OptionResourceNamespace({cluster_id: id});
  if (!cancelled) namespaces.value = response.items ?? [];
});

async function submit() {
  if (!pending || pending.cluster_id !== cluster.value || pending.namespace !== namespace.value || pending.manifest_content_secret !== manifest.value) {
    await ElMessageBox.confirm([clusters.value.find(item => item.id === cluster.value)?.name, namespace.value].filter(Boolean).join(' / '), t('manager.kube.confirm_manifest'), { type: 'warning' });
    pending = { operation_key: generateUUID(), cluster_id: cluster.value, namespace: namespace.value, manifest_content_secret: manifest.value };
  }
  running.value = true;
  try {
    result.value = await operationRecordService.CreateManifest(pending);
    manifest.value = '';
    pending = undefined;
    if (result.value.status === 3) emit('created');
  } finally { running.value = false; }
}
</script>
