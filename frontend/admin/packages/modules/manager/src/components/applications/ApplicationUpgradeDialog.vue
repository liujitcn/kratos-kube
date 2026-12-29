<template>
  <ProDrawer v-model="visible" :title="label('auto_upgrade')" :size="720" class="kube-detail-drawer" append-to-body destroy-on-close :close-on-click-modal="false" :show-close="!busy" :close-on-press-escape="!busy">
    <el-descriptions :column="2" border>
      <el-descriptions-item :label="label('namespace')">{{ deployment.namespace }}</el-descriptions-item>
      <el-descriptions-item :label="label('current_version')">{{ versionName(deployment.current_version_id) }}</el-descriptions-item>
      <el-descriptions-item :label="label('status')">{{ label(`auto_phase_${state?.phase || 'disabled'}`) }}</el-descriptions-item>
      <el-descriptions-item :label="label('auto_checked')">{{ state?.checked_at ? displayTime(state.checked_at) : '—' }}</el-descriptions-item>
      <el-descriptions-item :label="label('auto_tag')">{{ state?.latest_tag || '—' }}</el-descriptions-item>
      <el-descriptions-item :label="label('auto_candidate')">{{ versionName(state?.candidate_version_id) }}</el-descriptions-item>
    </el-descriptions>
    <el-alert v-if="state?.message" :title="state.message" :type="state.phase === 'succeeded' ? 'success' : 'warning'" :closable="false" />
    <el-alert type="info" :title="label('auto_hint')" :closable="false" />
    <el-form class="kube-field-form" label-position="top" :disabled="busy || deployment.status === 2">
      <el-form-item :label="label('auto_enable')"><el-switch v-model="policy.enabled" /></el-form-item>
      <template v-if="policy.enabled">
        <el-form-item :label="label('auto_target')" required>
          <el-select v-model="target" filterable :loading="loading" :placeholder="label('auto_target')">
            <el-option v-for="item in targets" :key="item.id" :label="item.id" :value="item.id" />
          </el-select>
          <el-text class="image-name">{{ selected?.image || label('auto_no_target') }}</el-text>
        </el-form-item>
        <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item :label="label('auto_scope')">
              <el-select v-model="policy.scope"><el-option v-for="value in ['patch','minor','major']" :key="value" :value="value" :label="label(`auto_${value}`)" /></el-select>
            </el-form-item>
            <el-form-item :label="label('auto_interval')"><el-input-number v-model="policy.interval_minutes" :min="1" :max="1440" :precision="0" /></el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="label('auto_mode')">
              <el-select v-model="policy.manual">
                <el-option :label="label('auto_manual')" :value="true" />
                <el-option :label="label('auto_upgrade')" :value="false" />
              </el-select>
            </el-form-item>
            <el-form-item :label="label('auto_timeout')"><el-input-number v-model="policy.timeout_seconds" :min="30" :max="3600" :precision="0" /></el-form-item>
          </el-col>
        </el-row>
        <el-form-item :label="label('auto_window')">
          <el-space wrap>
            <el-time-picker v-model="policy.window_start" format="HH:mm" value-format="HH:mm" :placeholder="label('auto_start')" @clear="policy.window_start = ''" />
            <el-time-picker v-model="policy.window_end" format="HH:mm" value-format="HH:mm" :placeholder="label('auto_end')" @clear="policy.window_end = ''" />
          </el-space>
        </el-form-item>
        <el-space wrap>
          <el-checkbox v-model="policy.rollback">{{ label('auto_rollback') }}</el-checkbox>
          <el-checkbox v-model="policy.notify">{{ label('auto_notify') }}</el-checkbox>
        </el-space>
      </template>
    </el-form>
    <template #footer>
      <el-button :disabled="busy" @click="visible = false">{{ t('common.action.close') }}</el-button>
      <el-button v-if="state?.policy?.enabled && state.phase !== 'approved'" :disabled="busy || dirty || deployment.status !== 3" :icon="Refresh" @click="submit('auto_check')">{{ label('auto_check') }}</el-button>
      <el-button v-if="state?.phase === 'pending'" type="success" :disabled="busy || dirty" :icon="Promotion" @click="submit('auto_approve')">{{ label('auto_approve') }}</el-button>
      <el-button type="primary" :loading="busy" :disabled="!valid || !dirty || deployment.status === 2" :icon="Check" @click="submit('auto_config')">{{ t('common.action.save') }}</el-button>
    </template>
  </ProDrawer>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { ElMessageBox } from 'element-plus';
import { Check, Promotion, Refresh } from '@element-plus/icons-vue';
import { parse } from 'yaml';
import { t } from '@liujitcn/kratos-admin-core';
import { generateUUID } from '@liujitcn/kratos-admin-core/utils';
import ProDrawer from '@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue';
import { clusterServiceService as api } from '../../api/manager/admin/v1/cluster_service';
import type { ClusterServiceDeployment, ClusterServiceReleaseRequest, ClusterServiceUpgradePolicy, ClusterServiceVersion } from '../../rpc/manager/admin/v1/cluster_service';
import { displayTime } from '../shared/display-fields';

const props = defineProps<{ deployment: ClusterServiceDeployment; versions: ClusterServiceVersion[] }>();
const visible = defineModel<boolean>({ required: true });
const emit = defineEmits<{ changed: [] }>();
const label = (key: string) => t(`manager.kube.application.${key}`);
const state = props.deployment.auto_upgrade;
const saved = state?.policy;
const policy = reactive<ClusterServiceUpgradePolicy>({
  enabled: Boolean(saved?.enabled), workload: saved?.workload || '', container: saved?.container || '',
  scope: saved?.scope || 'patch', interval_minutes: saved?.interval_minutes || 10, timeout_seconds: saved?.timeout_seconds || 300,
  window_start: saved?.window_start || '', window_end: saved?.window_end || '',
  manual: saved ? Boolean(saved.manual) : true, rollback: saved ? Boolean(saved.rollback) : true, notify: saved ? Boolean(saved.notify) : true,
});
const initial = JSON.stringify(policy);
const dirty = computed(() => JSON.stringify(policy) !== initial);
const busy = ref(false);
const loading = ref(false);
const targets = ref<{ id: string; image: string; workload: string; container: string }[]>([]);
const target = computed({
  get: () => policy.workload && policy.container ? [policy.workload, policy.container].join(' / ') : '',
  set: (value: string) => {
    const item = targets.value.find(row => row.id === value);
    policy.workload = item?.workload || '';
    policy.container = item?.container || '';
  },
});
const selected = computed(() => targets.value.find(item => item.id === target.value));
const valid = computed(() => !policy.enabled ? Boolean(saved?.enabled) : Boolean(selected.value && policy.interval_minutes && policy.timeout_seconds && ((!policy.window_start && !policy.window_end) || (policy.window_start && policy.window_end && policy.window_start !== policy.window_end))));

function versionName(id?: string) {
  return props.versions.find(row => row.id === id)?.version || '—';
}

onMounted(async () => {
  loading.value = true;
  try {
    const snapshot = await api.GetClusterServiceVersion({ id: props.deployment.current_version_id, expected_digest: '' });
    for (const row of snapshot.resources ?? []) {
      if (row.kind !== 'Deployment' || row.api_version !== 'apps/v1') continue;
      const containers = parse(row.manifest)?.spec?.template?.spec?.containers ?? [];
      for (const container of containers) {
        targets.value.push({ id: [row.name, container.name].join(' / '), workload: row.name, container: container.name, image: container.image });
      }
    }
    if (!saved && targets.value.length === 1 && targets.value[0]) target.value = targets.value[0].id;
  } finally {
    loading.value = false;
  }
});

async function submit(action: 'auto_config' | 'auto_check' | 'auto_approve') {
  const deployment = props.deployment;
  const request: ClusterServiceReleaseRequest = {
    action, cluster_service_id: deployment.cluster_service_id, cluster_id: deployment.cluster_id, namespace: deployment.namespace,
    version_id: action === 'auto_approve' ? state?.candidate_version_id || '' : deployment.current_version_id,
    auto_upgrade: action === 'auto_config' ? { ...policy } : undefined, policy_revision: state?.revision || '',
    operation_key: generateUUID(), expected_plan_digest: '',
  };
  busy.value = true;
  try {
    const preview = await api.PreviewClusterServiceRelease(request);
    if (preview.status !== 3 || !preview.plan_digest) return;
    const summary = [deployment.namespace, versionName(request.version_id), target.value].filter(Boolean).join(' · ');
    await ElMessageBox.confirm(summary, label(action), { type: 'warning' });
    await api.RunClusterServiceRelease({ ...request, expected_plan_digest: preview.plan_digest });
    visible.value = false;
    emit('changed');
  } finally {
    busy.value = false;
  }
}
</script>

<style scoped>
.el-alert, .kube-field-form { margin-top: 16px; }
.image-name { overflow-wrap: anywhere; margin-top: 6px; }
</style>
