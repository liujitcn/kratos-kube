<template>
  <el-dialog v-model="visible" :title="label('version_editor')" width="min(1000px, 96vw)" :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving" destroy-on-close>
    <el-form class="kube-field-form" label-position="right" label-width="var(--kube-label-width)" :disabled="saving || previewing">
      <div class="version-fields">
        <el-form-item :label="label('version')" required><el-input v-model="version" maxlength="64" /></el-form-item>
        <el-form-item :label="label('remark')"><el-input v-model="remark" maxlength="500" /></el-form-item>
        <el-form-item :label="label('cluster')" required>
          <el-select v-model="clusterId" filterable>
            <el-option v-for="item in clusters" :key="item.id" :label="item.name" :value="item.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="label('namespace')" required>
          <el-select v-model="namespace" filterable :disabled="!clusterId" :loading="loadingNamespaces">
            <el-option v-for="item in namespaces" :key="item" :label="item" :value="item" />
          </el-select>
        </el-form-item>
      </div>
      <el-space wrap class="toolbar">
        <el-button :icon="Document" @click="importVisible = true">{{ label('import_yaml') }}</el-button>
        <el-button :icon="CirclePlus" @click="resourceFormVisible = true">{{ label('add_resource') }}</el-button>
        <el-text type="info">{{ label('secret_retained') }}</el-text>
      </el-space>
      <div class="kube-inline-table">
        <ProTable row-key="identity_hash" :data="resources" :pagination="false" :tool-button="false" :columns="[
          { prop: 'kind', label: label('kind'), minWidth: 150 },
          { prop: 'name', label: t('manager.kube.field.name'), minWidth: 150 },
          { prop: 'api_version', label: label('api_version'), minWidth: 130 },
          { prop: 'status', label: label('status'), width: 120 },
          { prop: 'operation', label: t('common.field.action'), fixed: 'right', cellType: 'actions', actions: [
            { label: 'YAML', type: 'primary', link: true, icon: Document, onClick: ({ $index }) => editResource($index) },
            { label: t('common.action.delete'), type: 'danger', link: true, icon: Delete, onClick: ({ $index }) => { resources.splice($index, 1) } }
          ] }
        ]">
          <template #status="{ row }"><el-tag v-if="row.sensitive" type="warning">Secret</el-tag><el-tag v-else :type="row.changed ? 'warning' : 'info'">{{ label(row.changed ? 'modified' : 'retained') }}</el-tag></template>
        </ProTable>
      </div>
    </el-form>
    <div v-if="preview" ref="previewPanel" class="kube-inline-table preview-panel">
      <el-alert :type="canSave ? 'success' : 'error'" :title="preview.message || label(canSave ? 'preview_ready' : 'preview_failed')" :closable="false" show-icon>
        <template v-if="failedItem" #default>{{ failedItem.kind }}/{{ failedItem.name }} · {{ failedItem.message }}</template>
      </el-alert>
      <ApplicationReleaseItems v-if="preview.items?.length" :items="preview.items" />
    </div>
    <template #footer>
      <div class="version-footer">
        <el-text v-if="!preview && !saving" type="info">{{ label('version_preview_hint') }}</el-text>
        <div>
          <el-button :icon="Close" :disabled="saving" @click="visible = false">{{ t('common.action.cancel') }}</el-button>
          <el-button :icon="View" :disabled="!canPreview" :loading="previewing" @click="loadPreview">{{ label('preview') }}</el-button>
          <el-button type="primary" :icon="Check" :disabled="!canSave" :loading="saving" @click="save">{{ label('save_draft') }}</el-button>
        </div>
      </div>
    </template>
    <el-dialog v-model="importVisible" append-to-body :title="label('import_yaml')" width="min(800px, 94vw)">
      <input type="file" accept=".yaml,.yml,.json" @change="readFile" />
      <el-input v-model="manifest" type="textarea" :rows="14" spellcheck="false" />
      <template #footer><el-button type="primary" :icon="CirclePlus" :disabled="!manifest" @click="addManifest">{{ label('parse_add') }}</el-button></template>
    </el-dialog>
    <el-dialog v-model="resourceFormVisible" append-to-body :title="label('add_resource')" width="540px">
      <el-form class="kube-field-form" label-position="right" label-width="var(--kube-label-width)">
        <el-form-item :label="label('kind')"><el-select v-model="kind" style="width:100%"><el-option v-for="item in kinds" :key="item" :label="item" :value="item" /></el-select></el-form-item>
        <el-form-item :label="label('name')"><el-input v-model="name" /></el-form-item>
        <el-form-item v-if="['Deployment','StatefulSet','DaemonSet','Job','CronJob'].includes(kind)" :label="label('image')"><el-input v-model="image" placeholder="nginx:1.27" /></el-form-item>
        <el-form-item v-if="['Deployment','StatefulSet'].includes(kind)" :label="label('replicas')"><el-input-number v-model="replicas" :min="1" /></el-form-item>
        <el-form-item v-if="['Service','Ingress'].includes(kind)" :label="label('service_port')"><el-input-number v-model="port" :min="1" :max="65535" /></el-form-item>
        <el-form-item v-if="kind === 'Ingress'" :label="label('service_name')"><el-input v-model="service" /></el-form-item>
        <el-form-item v-if="kind === 'Ingress'" :label="label('host')"><el-input v-model="host" /></el-form-item>
      </el-form>
      <template #footer><el-button type="primary" :icon="CirclePlus" :disabled="!name" @click="addTemplate">{{ label('parse_add') }}</el-button></template>
    </el-dialog>
    <el-dialog v-model="yamlVisible" append-to-body :title="'YAML · ' + resources[editing]?.name" width="min(800px, 94vw)">
      <el-alert v-if="resources[editing]?.sensitive && !resources[editing]?.changed" :title="label('secret_replace')" type="warning" :closable="false" />
      <el-input v-model="yamlContent" type="textarea" :rows="16" spellcheck="false" />
      <template #footer><el-button type="primary" :icon="Check" :disabled="!yamlContent" @click="saveResource">{{ t('common.action.save') }}</el-button></template>
    </el-dialog>
  </el-dialog>
</template>

<script setup lang="ts">
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import { computed, ref, watch } from 'vue';
import { ElMessage } from 'element-plus';
import { Check, CirclePlus, Close, Delete, Document, View } from '@element-plus/icons-vue';
import { parseAllDocuments } from 'yaml';
import { t } from '@liujitcn/kratos-admin-core';
import { clusterServiceService as api } from '../../api/manager/admin/v1/cluster_service';
import ApplicationReleaseItems from './ApplicationReleaseItems.vue';
import { useVersionPreview } from './version-preview';
import { resourceInfoService } from '../../api/manager/admin/v1/resource_info';
import type { ClusterInfoOption } from '../../rpc/manager/admin/v1/cluster_info';
import type { ClusterServiceDeployment, ClusterServiceVersionDetail } from '../../rpc/manager/admin/v1/cluster_service';

const props = defineProps<{ applicationId: string; clusters: ClusterInfoOption[]; deployments: ClusterServiceDeployment[]; base?: ClusterServiceVersionDetail; edit?: boolean }>();
const visible = defineModel<boolean>({ required: true });
const emit = defineEmits<{ saved: [] }>();
const label = (key: string) => t(`manager.kube.application.${key}`);
const { clusterId, namespace, version, remark, resources, preview, previewing, saving, canPreview, canSave, loadPreview, saveDraft } =
  useVersionPreview(props, api.SaveClusterServiceVersion);
const namespaces = ref<string[]>([]);
const loadingNamespaces = ref(false);
const previewPanel = ref<HTMLElement>();
const failedItem = computed(() => preview.value?.items?.find(item => item.status === 'failed'));
watch(clusterId, async (id, _, onCleanup) => {
  namespaces.value = [];
  loadingNamespaces.value = Boolean(id);
  if (!id) return;
  let current = true;
  onCleanup(() => { current = false; });
  try {
    const result = await resourceInfoService.OptionResourceNamespace({ cluster_id: id, tenant_id: '', project_id: '' });
    if (current) namespaces.value = result.items ?? [];
  } finally {
    if (current) loadingNamespaces.value = false;
  }
}, { immediate: true });
watch(preview, () => previewPanel.value?.scrollIntoView({ block: 'nearest' }), { flush: 'post' });
const importVisible = ref(false);
const resourceFormVisible = ref(false);
const yamlVisible = ref(false);
const manifest = ref('');
const editing = ref(-1);
const yamlContent = ref('');
const kinds = ['Deployment', 'StatefulSet', 'DaemonSet', 'Job', 'CronJob', 'Service', 'Ingress', 'ConfigMap', 'Secret', 'PersistentVolumeClaim'];
const kind = ref('Deployment');
const name = ref('');
const image = ref('nginx:1.27');
const replicas = ref(1);
const port = ref(80);
const service = ref('');
const host = ref('');
async function readFile(event: Event) { const file = (event.target as HTMLInputElement).files?.[0]; if (file) manifest.value = await file.text(); }
async function parsed(raw: string) {
  const response = await api.PreviewClusterServiceManifest({ manifest_content_secret: raw });
  return response.resources ?? [];
}
async function addManifest() {
  const items = await parsed(manifest.value);
  // 服务端预览隐藏 Secret 内容，使用本地原始清单保留敏感资源。
  const originals = new Map<string, string>();
  if (items.some(row => row.sensitive)) {
    for (const document of parseAllDocuments(manifest.value, { version: '1.1' })) {
      if (document.errors.length) { ElMessage.warning(label('resource_identity')); return; }
      const value = document.toJS();
      if (!value) continue;
      const objects = value.apiVersion === 'v1' && value.kind === 'List' ? value.items : [value];
      for (const object of objects) {
        if (object.kind === 'Secret' && object.apiVersion === 'v1') {
          originals.set(object.metadata.name, JSON.stringify(object));
        }
      }
    }
    if (items.some(row => row.sensitive && !originals.has(row.name))) {
      ElMessage.warning(label('resource_identity'));
      return;
    }
  }
  addRows(items.map(row => ({ ...row, raw: row.sensitive ? originals.get(row.name)! : row.manifest, changed: true })));
  manifest.value = ''; importVisible.value = false;
}
function addRows(items: typeof resources.value) {
  for (const row of items) {
    const index = resources.value.findIndex(item => item.identity_hash === row.identity_hash);
    if (index < 0) resources.value.push(row); else resources.value[index] = row;
  }
}
async function addTemplate() {
  const metadata = { name: name.value };
  const pod = { metadata: { labels: { app: name.value } }, spec: { containers: [{ name: name.value, image: image.value }] } };
  const selector = { matchLabels: { app: name.value } };
  const objects: Record<string, unknown> = {
    Deployment: { apiVersion: 'apps/v1', spec: { replicas: replicas.value, selector, template: pod } },
    StatefulSet: { apiVersion: 'apps/v1', spec: { serviceName: name.value, replicas: replicas.value, selector, template: pod } },
    DaemonSet: { apiVersion: 'apps/v1', spec: { selector, template: pod } },
    Job: { apiVersion: 'batch/v1', spec: { template: { ...pod, spec: { ...pod.spec, restartPolicy: 'Never' } } } },
    CronJob: { apiVersion: 'batch/v1', spec: { schedule: '0 * * * *', jobTemplate: { spec: { template: { ...pod, spec: { ...pod.spec, restartPolicy: 'Never' } } } } } },
    Service: { apiVersion: 'v1', spec: { selector: { app: name.value }, ports: [{ port: port.value, targetPort: port.value }] } },
    Ingress: { apiVersion: 'networking.k8s.io/v1', spec: { rules: [{ host: host.value, http: { paths: [{ path: '/', pathType: 'Prefix', backend: { service: { name: service.value, port: { number: port.value } } } }] } }] } },
    ConfigMap: { apiVersion: 'v1', data: {} }, Secret: { apiVersion: 'v1', type: 'Opaque', stringData: {} },
    PersistentVolumeClaim: { apiVersion: 'v1', spec: { accessModes: ['ReadWriteOnce'], resources: { requests: { storage: '1Gi' } } } },
  };
  const raw = JSON.stringify({ ...objects[kind.value] as object, kind: kind.value, metadata });
  const rows = await parsed(raw);
  addRows(rows.map(row => ({ ...row, raw: row.sensitive ? raw : row.manifest, changed: true })));
  resourceFormVisible.value = false; name.value = '';
}
function editResource(index: number) { editing.value = index; yamlContent.value = resources.value[index]?.raw ?? ''; yamlVisible.value = true; }
async function saveResource() {
  const rows = await parsed(yamlContent.value);
  if (rows.length !== 1 || rows[0]?.identity_hash !== resources.value[editing.value]?.identity_hash) { ElMessage.warning(label('resource_identity')); return; }
  const row = rows[0]!;
  resources.value[editing.value] = { ...row, raw: yamlContent.value, changed: true };
  yamlVisible.value = false;
}
async function save() {
  if (await saveDraft()) {
    emit('saved');
    visible.value = false;
  }
}
</script>

<style scoped>
.version-fields { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 360px), 1fr)); }
.toolbar { margin-block: 10px; }
.preview-panel { margin-top: 16px; }
.version-footer { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; text-align: start; }
.version-footer > div { margin-inline-start: auto; }
</style>
