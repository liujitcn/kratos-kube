<template>
  <el-dialog v-model="visible" :title="label('version_editor')" width="min(1000px, 96vw)" :close-on-click-modal="false" destroy-on-close>
    <el-form class="kube-field-form" label-position="right" label-width="var(--kube-label-width)" :disabled="saving">
      <el-space alignment="start" fill wrap>
        <el-form-item :label="label('version')" required><el-input v-model="version" maxlength="64" /></el-form-item>
        <el-form-item :label="label('remark')"><el-input v-model="remark" maxlength="500" /></el-form-item>
      </el-space>
      <el-space wrap class="toolbar">
        <el-button :icon="Document" @click="importVisible = true">{{ label('import_yaml') }}</el-button>
        <el-button :icon="CirclePlus" @click="resourceFormVisible = true">{{ label('add_resource') }}</el-button>
        <el-text type="info">{{ label('secret_retained') }}</el-text>
      </el-space>
      <div class="kube-inline-table">
        <ProTable row-key="identity_hash" :data="resources" :pagination="false" :tool-button="false" :columns="[
          { prop: 'kind', label: label('kind'), minWidth: 150 },
          { prop: 'name', label: label('name'), minWidth: 150 },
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
    <template #footer>
      <el-button :icon="Close" @click="visible = false">{{ t('common.action.cancel') }}</el-button>
      <el-button type="primary" :icon="Check" :disabled="!version || saving" :loading="saving" @click="save">{{ label('save_draft') }}</el-button>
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
import { ref } from 'vue';
import { ElMessage } from 'element-plus';
import { Check, CirclePlus, Close, Delete, Document } from '@element-plus/icons-vue';
import { parseAllDocuments } from 'yaml';
import { t } from '@liujitcn/kratos-admin-core';
import { clusterServiceService as api } from '../../api/manager/admin/v1/cluster_service';
import type { ClusterServiceResource, ClusterServiceVersionDetail } from '../../rpc/manager/admin/v1/cluster_service';

const props = defineProps<{ applicationId: string; base?: ClusterServiceVersionDetail; edit?: boolean }>();
const visible = defineModel<boolean>({ required: true });
const emit = defineEmits<{ saved: [] }>();
const label = (key: string) => t(`manager.kube.application.${key}`);
type DraftResource = ClusterServiceResource & { raw: string; changed: boolean };
const resources = ref<DraftResource[]>((props.base?.resources ?? []).map(row => ({ ...row, raw: row.manifest, changed: false })));
const version = ref(props.edit ? props.base?.version?.version ?? '' : '');
const remark = ref(props.edit ? props.base?.version?.remark ?? '' : '');
const saving = ref(false);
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
function addRows(items: DraftResource[]) {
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
  saving.value = true;
  try {
    await api.SaveClusterServiceVersion({ id: props.edit ? props.base?.version?.id ?? '' : '', cluster_service_id: props.applicationId, version: version.value, remark: remark.value,
      base_version_id: props.edit ? '' : props.base?.version?.id ?? '', expected_digest: props.edit ? props.base?.version?.digest ?? '' : '', replace_resources: true,
      retained_resource_hashes: resources.value.filter(row => !row.changed).map(row => row.identity_hash), manifest_content_secret: resources.value.filter(row => row.changed).map(row => row.raw).join('\n---\n') });
    emit('saved'); visible.value = false;
  } finally { saving.value = false; }
}
</script>

<style scoped>
.toolbar { margin-block: 10px; }
</style>
