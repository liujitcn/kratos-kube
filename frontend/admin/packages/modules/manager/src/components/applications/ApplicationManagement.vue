<template>
  <div class="applications kube-search-page">
    <ProTable ref="table" row-key="id" :columns="applicationColumns" :request-api="requestApplications" :header-actions="applicationHeaderActions" :tool-button="['setting', 'search']" :request-auto="false">
      <template #project="{ row }">{{ scope.label(row) }}</template>
      <template #source="{ row }">{{ label(`source_${row.source}`) }}</template>
      <template #status="{ row }"><el-tag :type="row.status === 1 ? 'success' : 'info'">{{ label(row.status === 1 ? 'active' : 'inactive') }}</el-tag></template>
    </ProTable>
    <el-dialog v-model="formVisible" :title="label(form.id ? 'edit' : importMode ? 'import_yaml' : 'create')" width="min(820px, 95vw)" destroy-on-close>
      <el-form class="kube-field-form" label-position="right" label-width="var(--kube-label-width)" :disabled="saving">
        <el-form-item v-if="!form.id || owners.some(item => item.value === owner)" :label="label('project')" required><el-select v-model="owner" :disabled="Boolean(form.id)" filterable style="width:100%"><el-option v-for="item in owners" :key="item.value" :label="item.label" :value="item.value" /></el-select></el-form-item>
        <el-form-item :label="label('name')" required><el-input v-model="form.name" maxlength="100" /></el-form-item>
        <el-form-item :label="label('code')" required><el-input v-model="form.code" maxlength="64" /></el-form-item>
        <el-form-item :label="label('remark')"><el-input v-model="form.remark" type="textarea" maxlength="500" /></el-form-item>
        <el-form-item :label="label('status')"><el-radio-group v-model="form.status"><el-radio :value="1">{{ label('active') }}</el-radio><el-radio :value="2">{{ label('inactive') }}</el-radio></el-radio-group></el-form-item>
        <template v-if="importMode">
          <el-form-item :label="label('version')" required><el-input v-model="form.initial_version" /></el-form-item>
          <el-form-item label="YAML" required><input type="file" accept=".yaml,.yml,.json" @change="readFile" /><el-input v-model="form.manifest_content_secret" type="textarea" :rows="10" spellcheck="false" @input="invalidatePreview" /></el-form-item>
          <el-button :icon="View" :disabled="!form.manifest_content_secret" @click="previewManifest">{{ label('preview') }}</el-button>
        </template>
      </el-form>
      <template #footer><el-button :icon="Close" @click="formVisible=false">{{ t('common.action.cancel') }}</el-button><el-button type="primary" :icon="Check" :loading="saving" :disabled="!owner || !form.name || !form.code || (importMode && (!form.initial_version || !importPreview.length))" @click="saveForm">{{ t('common.action.save') }}</el-button></template>
    </el-dialog>
    <ProDrawer
      v-model="previewVisible"
      :title="`YAML · ${label('preview')}`"
      :size="820"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
    >
      <div class="kube-inline-table">
        <ProTable row-key="identity_hash" :data="importPreview" :pagination="false" :tool-button="false" :columns="[
          { prop: 'kind', label: label('kind') },
          { prop: 'name', label: label('name') },
          { prop: 'api_version', label: label('api_version') }
        ]" />
      </div>
    </ProDrawer>
    <ProDrawer
      v-model="detailVisible"
      :title="detail?.application?.name"
      :size="1200"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
    >
      <el-tabs v-if="detail?.application" v-model="active">
        <el-tab-pane :label="label('overview')" name="overview">
          <el-alert v-if="external" :title="label('external_hint')" type="info" :closable="false" />
          <el-descriptions direction="horizontal" :column="2" border>
            <el-descriptions-item :label="label('name')">{{ detail.application.name }}</el-descriptions-item><el-descriptions-item :label="label('code')">{{ detail.application.code }}</el-descriptions-item>
            <el-descriptions-item v-if="scope.label(detail.application)" :label="label('project')">{{ scope.label(detail.application) }}</el-descriptions-item><el-descriptions-item :label="label('latest_version')">{{ detail.application.latest_version || '—' }}</el-descriptions-item>
            <el-descriptions-item :label="label('deployments')">{{ detail.application.deployment_count ?? detail.deployments.length }}</el-descriptions-item><el-descriptions-item :label="label('remark')">{{ detail.application.remark }}</el-descriptions-item>
          </el-descriptions>
          <el-space class="toolbar"><el-button v-if="canEditVersion" type="primary" :icon="CirclePlus" @click="openVersionEditor()">{{ label('new_version') }}</el-button><el-button v-if="!external && BUTTONS['kube:operation:deploy']" :icon="Promotion" :disabled="!published.length" @click="openRelease()">{{ label('deploy') }}</el-button></el-space>
        </el-tab-pane>
        <el-tab-pane :label="label('resources')" name="resources">
          <SearchForm :columns="[{ prop: 'version', label: label('version') }]" :search-col="2" :search="loadResourceVersion" :reset="() => {}" :show-operation="false">
            <template #version>
              <el-select v-model="resourceVersion" :placeholder="label('version')" @change="loadResourceVersion">
                <el-option v-for="item in detail.versions" :key="item.id" :label="item.version" :value="item.id" />
              </el-select>
            </template>
          </SearchForm>
          <el-tabs v-model="resourceCategory"><el-tab-pane v-for="item in categories" :key="item" :label="label(item)" :name="item" /></el-tabs>
          <div class="kube-inline-table">
            <ProTable row-key="identity_hash" :data="filteredResources" :pagination="false" :tool-button="['setting', 'search']" :header-actions="resourceHeaderActions" :columns="[
              { prop: 'kind', label: label('kind'), width: 180 },
              { prop: 'name', label: label('name') },
              { prop: 'api_version', label: label('api_version') },
              { prop: 'operation', label: t('common.field.action'), fixed: 'right', cellType: 'actions', actions: [
                { label: 'YAML', type: 'primary', link: true, icon: Document, onClick: ({ row }) => showYaml(row.manifest) }
              ] }
            ]" />
          </div>
        </el-tab-pane>
        <el-tab-pane :label="label('versions')" name="versions">
          <SearchForm :columns="[
            { prop: 'source_version', label: label('source_version') },
            { prop: 'target_version', label: label('target_version') }
          ]" :search-col="2" :search="() => {}" :reset="() => {}" :show-operation="false">
            <template #source_version>
              <el-select v-model="compareFrom" :placeholder="label('source_version')" style="width:180px"><el-option v-for="item in detail.versions" :key="item.id" :label="item.version" :value="item.id" /></el-select>
            </template>
            <template #target_version>
              <el-select v-model="compareTo" :placeholder="label('target_version')" style="width:180px"><el-option v-for="item in detail.versions" :key="item.id" :label="item.version" :value="item.id" /></el-select>
            </template>
          </SearchForm>
          <div class="kube-inline-table application-version-table">
            <ProTable row-key="id" :data="detail.versions" :pagination="false" :tool-button="['setting', 'search']" :header-actions="versionHeaderActions" :columns="[
              { prop: 'version', label: label('version'), width: 140 },
              { prop: 'remark', label: label('remark') },
              { prop: 'status', label: label('status'), width: 120 },
              { prop: 'created_at', label: label('created_at'), render: ({ row }) => displayTime(row.created_at), minWidth: 190 },
              { prop: 'operation', label: t('common.field.action'), fixed: 'right', cellType: 'actions', actions: [
                { label: label('resources'), type: 'primary', link: true, icon: Box, onClick: ({ row }) => selectVersion(row.id) },
                { label: label('edit_draft'), type: 'primary', link: true, icon: EditPen, hidden: ({ row }) => !canEditVersion || row.status !== 1, onClick: ({ row, $index }) => { openVersionEditor(row as ClusterServiceVersion,row.status===1) } },
                { label: label('copy_version'), type: 'primary', link: true, icon: CopyDocument, hidden: ({ row }) => !canEditVersion || row.status === 1, onClick: ({ row, $index }) => { openVersionEditor(row as ClusterServiceVersion,row.status===1) } },
                { label: label('publish'), type: 'success', link: true, icon: Promotion, hidden: ({ row }) => !((!external && BUTTONS['kube:application:version'] && row.status===1)), onClick: ({ row, $index }) => publish(row as ClusterServiceVersion) }
              ] }
            ]">
              <template #status="{ row }"><el-tag :type="row.status===2?'success':'info'">{{ label(row.status===2?'published':'draft') }}</el-tag></template>
            </ProTable>
          </div>
        </el-tab-pane>
        <el-tab-pane :label="label('deployments')" name="deployments">
          <div class="kube-inline-table">
            <ProTable row-key="id" :data="detail.deployments" :pagination="false" :tool-button="false" :header-actions="deploymentHeaderActions" :columns="[
              { prop: 'cluster', label: label('cluster') },
              { prop: 'namespace', label: label('namespace') },
              { prop: 'current_version', label: label('current_version') },
              { prop: 'desired_version', label: label('desired_version') },
              { prop: 'auto_upgrade', label: label('auto_upgrade'), minWidth: 130 },
              { prop: 'status', label: label('status') },
              { prop: 'operation', label: t('common.field.action'), fixed: 'right', cellType: 'actions', actions: [
                { label: label('runtime_resources'), type: 'primary', link: true, icon: Monitor, onClick: ({ row }) => { runtimeDeploymentId=row.id;active='runtime' } },
                { label: label('release'), type: 'primary', link: true, icon: Promotion, hidden: ({ row }) => !((!external && BUTTONS['kube:operation:deploy'] && row.status!==6)), onClick: ({ row, $index }) => openRelease(row as ClusterServiceDeployment) },
                { label: label('auto_upgrade'), type: 'primary', link: true, icon: Refresh, hidden: ({ row }) => !canAutoUpgrade || !row.current_version_id || row.status === 6, onClick: ({ row }) => openUpgrade(row as ClusterServiceDeployment) },
                { label: label('release_history'), type: 'primary', link: true, icon: Timer, onClick: ({ row }) => selectHistory(row.id) }
              ] }
            ]">
              <template #cluster="{ row }">{{ scope.label({cluster_id:row.cluster_id}) }}</template>
              <template #current_version="{ row }">{{ versionName(row.current_version_id) }}</template>
              <template #auto_upgrade="{ row }"><el-tag v-if="row.auto_upgrade" :type="['error','failed','preflight_failed','unknown','rolled_back'].includes(row.auto_upgrade.phase) ? 'warning' : 'info'">{{ label(`auto_phase_${row.auto_upgrade.phase}`) }}</el-tag><span v-else>—</span></template>
              <template #desired_version="{ row }">{{ versionName(row.desired_version_id) }}</template>
              <template #status="{ row }"><el-tag>{{ label(`deployment_status_${row.status}`) }}</el-tag></template>
            </ProTable>
          </div>
        </el-tab-pane>
        <el-tab-pane :label="label('runtime_resources')" name="runtime" lazy>
          <SearchForm v-if="external" :columns="[{ prop: 'deployment', label: label('deployments') }]" :search-col="2" :search="() => {}" :reset="() => {}" :show-operation="false">
            <template #deployment>
              <el-select v-model="runtimeDeploymentId" :placeholder="label('deployments')">
                <el-option v-for="item in detail.deployments" :key="item.id" :label="[scope.label(item), item.namespace].filter(Boolean).join(' / ') || '—'" :value="item.id" />
              </el-select>
            </template>
          </SearchForm>
          <ResourceDetail v-if="active === 'runtime' && external && externalResource" :key="externalResource.id" :row="externalResource" :scope="scope" />
          <div v-else-if="active === 'runtime' && runtimeConfig && !external" class="runtime-table">
            <KubeTable :key="runtimeDeploymentId" :config="runtimeConfig" />
          </div>
          <el-empty v-else-if="active === 'runtime'" />
        </el-tab-pane>
        <el-tab-pane :label="label('release_history')" name="history">
          <SearchForm :columns="[{ prop: 'deployment', label: label('deployments') }]" :search-col="2" :search="loadHistory" :reset="() => {}" :show-operation="false">
            <template #deployment>
              <el-select v-model="historyDeployment" :placeholder="label('deployments')" @change="loadHistory">
                <el-option v-for="item in detail.deployments" :key="item.id" :label="[scope.label(item), item.namespace].filter(Boolean).join(' / ') || '—'" :value="item.id" />
              </el-select>
            </template>
          </SearchForm>
          <div class="kube-inline-table release-history-table">
            <ProTable row-key="id" :data="history" :pagination="false" :tool-button="false" :columns="[
              { prop: 'version', label: label('version') },
              { prop: 'action', label: label('action') },
              { prop: 'status', label: label('status') },
              { prop: 'created_at', label: label('created_at'), render: ({ row }) => displayTime(row.created_at), minWidth: 180 },
              { prop: 'error_message', label: label('message') },
              { prop: 'operation', label: t('common.field.action'), fixed: 'right', cellType: 'actions', actions: [
                { label: t('common.action.detail'), type: 'primary', link: true, icon: View, onClick: ({ row }) => { releaseItems=row.items ?? []; historyVisible=true } }
              ] }
            ]">
              <template #version="{ row }">{{ versionName(row.application_version_id) }}</template>
              <template #action="{ row }">{{ enumLabel('operation_record', 'action', row.action) }}</template>
              <template #status="{ row }">{{ enumLabel('operation_record','status',row.status) }}</template>
            </ProTable>
          </div>
        </el-tab-pane>
      </el-tabs>
    </ProDrawer>
    <ApplicationVersionEditor v-if="canEditVersion && editorVisible && detail?.application" v-model="editorVisible" append-to-body :application-id="detail.application.id" :clusters="applicationClusters" :deployments="detail.deployments" :base="editorSnapshot" :edit="editingDraft" @saved="refreshDetail" />
    <ApplicationUpgradeDialog v-if="canAutoUpgrade && upgradeVisible && upgradeDeployment && detail" v-model="upgradeVisible" :deployment="upgradeDeployment" :versions="detail.versions" @changed="refreshDetail" />
    <ApplicationReleaseDialog v-if="releaseVisible && detail?.application" v-model="releaseVisible" :application-id="detail.application.id" :clusters="applicationClusters" :versions="detail.versions" :deployment="releaseDeployment" @released="refreshDetail" />
    <ProDrawer v-model="yamlVisible" title="YAML" :size="900" class="kube-detail-drawer" append-to-body destroy-on-close>
      <pre v-if="yaml?.trim()" class="yaml">{{ yaml }}</pre>
      <el-empty v-else :image-size="64" />
    </ProDrawer>
    <ProDrawer
      v-model="compareVisible"
      :title="label('compare')"
      :size="1000"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
    >
      <div class="kube-inline-table">
        <ProTable row-key="identity_hash" :data="differences" :pagination="false" :tool-button="false" :columns="[
          { prop: 'kind', label: label('kind') },
          { prop: 'name', label: label('name') },
          { prop: 'action', label: label('action') },
          { prop: 'source_version', label: label('source_version') },
          { prop: 'target_version', label: label('target_version') }
        ]">
          <template #kind="{row}">{{ (row.target || row.source)?.kind }}</template>
          <template #name="{row}">{{ (row.target || row.source)?.name }}</template>
          <template #action="{row}">{{ label(row.change) }}</template>
          <template #source_version="{row}"><el-button v-if="row.source" link :icon="Document" @click="showYaml(row.source.manifest)">YAML</el-button></template>
          <template #target_version="{row}"><el-button v-if="row.target" link :icon="Document" @click="showYaml(row.target.manifest)">YAML</el-button></template>
        </ProTable>
      </div>
    </ProDrawer>
    <ProDrawer
      v-model="historyVisible"
      :title="label('release_history')"
      :size="850"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
    >
      <div class="kube-inline-table">
        <ApplicationReleaseItems :items="releaseItems" />
      </div>
    </ProDrawer>
  </div>
</template>

<script setup lang="ts">
import { displayTime } from '../shared/display-fields';
import SearchForm from "@liujitcn/kratos-admin-core/components/SearchForm/index.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance, SearchRenderScope } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { computed, h, onMounted, reactive, ref, watch } from 'vue';
import { ElOption, ElSelect } from 'element-plus';
import { confirmAction, handleConfirmDismissal } from '@liujitcn/kratos-admin-core/utils';
import { Box, Check, CirclePlus, Close, CopyDocument, DataAnalysis, Delete, Document, EditPen, Monitor, Promotion, Refresh, Timer, View } from '@element-plus/icons-vue';
import { t } from '@liujitcn/kratos-admin-core';
import { useAuthButtons } from '@liujitcn/kratos-admin-core/auth';
import ClusterScopeSelect from '../clusters/ClusterScopeSelect.vue';
import ProDrawer from '@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue';
import KubeTable from '../resources/KubeTable.vue';
import { resourceInfoTable } from '../resources/resource_info';
import ResourceDetail from '../resources/ResourceDetail.vue';
import type { Row } from '../shared/types';
import { resourceInfoService } from '../../api/manager/admin/v1/resource_info';
import { useClusterScope } from '../clusters/cluster-scope';
import { enumLabel } from '../shared/enums';
import { applicationDetail } from './delivery';
import ApplicationVersionEditor from './ApplicationVersionEditor.vue';
import ApplicationUpgradeDialog from './ApplicationUpgradeDialog.vue';
import ApplicationReleaseDialog from './ApplicationReleaseDialog.vue';
import ApplicationReleaseItems from './ApplicationReleaseItems.vue';
import { clusterServiceService as api } from '../../api/manager/admin/v1/cluster_service';
import type { ClusterService, ClusterServiceDeployment, ClusterServiceDetail, ClusterServiceReleaseItem, ClusterServiceReleaseRecord, ClusterServiceResource, ClusterServiceResourceDifference, ClusterServiceVersion, ClusterServiceVersionDetail, SaveClusterServiceRequest } from '../../rpc/manager/admin/v1/cluster_service';
const props=defineProps<{initialApplicationId?:string}>();
const label = (key: string) => t(`manager.kube.application.${key}`);
const { BUTTONS } = useAuthButtons();
const scope = useClusterScope();
const owners = computed(() => scope.projects.value.map(item => ({ value: `${item.tenant_id}:${item.project_id}`, label: item.label })));
const owner = ref('');
const table = ref<ProTableInstance>();
const renderProjectSearch = ({ searchParam }: SearchRenderScope) => h(ClusterScopeSelect, {
  scope, project: true, modelValue: String(searchParam.tenant_project_tree_value || ''),
  'onUpdate:modelValue': value => { searchParam.tenant_project_tree_value = value; },
});
renderProjectSearch.inheritAttrs = false;
const applicationColumns = computed<ColumnProps[]>(() => [
  { prop: 'project', label: scope.scopeLabel.value, minWidth: 160, search: { key: 'tenant_project_tree_value', render: renderProjectSearch } },
  { prop: 'name', label: label('name'), minWidth: 160, search: { el: 'input', key: 'keyword', label: t('manager.kube.field.keyword') } },
  { prop: 'code', label: label('code'), minWidth: 130 },
  { prop: 'source', label: label('source'), minWidth: 110 },
  { prop: 'latest_version', label: label('latest_version'), minWidth: 110 },
  { prop: 'deployment_count', label: label('deployments'), width: 110 },
  { prop: 'status', label: label('status'), width: 100 },
  { prop: 'operation', label: t('common.field.action'), fixed: 'right', cellType: 'actions', actions: [
    { label: t('common.action.detail'), type: 'primary', link: true, icon: View, onClick: ({ row }) => openDetail(row.id) },
    { label: t('common.action.edit'), type: 'primary', link: true, icon: EditPen, hidden: () => !BUTTONS.value['kube:application:save'], onClick: ({ row }) => openForm(false, row as ClusterService) },
    { label: t('common.action.delete'), type: 'danger', link: true, icon: Delete, hidden: () => !BUTTONS.value['kube:application:delete'], onClick: ({ row }) => remove(row as ClusterService) },
  ] },
]);
const applicationHeaderActions = computed<HeaderActionProps[]>(() => {
  if (!BUTTONS.value['kube:application:save']) return [];
  return [
    { label: label('create'), type: 'primary', icon: CirclePlus, onClick: () => openForm(false) },
    { label: label('import_yaml'), icon: Document, onClick: () => openForm(true) },
  ];
});
let formRevision = 0;
let fileRevision = 0;
let detailRevision = 0;
let versionRevision = 0;
let historyRevision = 0;
const formVisible=ref(false); const importMode=ref(false); const saving=ref(false);
const form=reactive<SaveClusterServiceRequest>({id:'',tenant_id:'',project_id:'',code:'',name:'',remark:'',status:1,initial_version:'',manifest_content_secret:''});
const importPreview=ref<ClusterServiceResource[]>([]);
const previewVisible = ref(false);
const detailVisible=ref(false); const detail=ref<ClusterServiceDetail>(); const active=ref('overview');
const applicationClusters = computed(() => scope.clusters.value.filter(row => row.tenant_id === detail.value?.application?.tenant_id && row.name));
const external=computed(()=>['helm','gitops','observed'].includes(detail.value?.application?.source??''));
const canEditVersion = computed(() => !external.value && BUTTONS.value['kube:application:version'] && BUTTONS.value['kube:operation:deploy']);
const canAutoUpgrade = computed(() => canEditVersion.value && BUTTONS.value['kube:application:auto-upgrade']);
const published=computed(()=>detail.value?.versions.filter(item=>item.status===2) ?? []);
const resourceVersion=ref(''); const snapshot=ref<ClusterServiceVersionDetail>(); const resourceCategory=ref('all');
const categories=['all','workloads','network','config','storage','custom'];
const filteredResources=computed(()=> (snapshot.value?.resources ?? []).filter(row => resourceCategory.value==='all' || category(row.kind)===resourceCategory.value));
const resourceHeaderActions = computed<HeaderActionProps[]>(() => {
  if (!canEditVersion.value || !snapshot.value?.version) return [];
  const version = snapshot.value.version;
  return [{ label: label(version.status === 1 ? 'edit_draft' : 'copy_version'), icon: version.status === 1 ? EditPen : CopyDocument, onClick: () => openVersionEditor(version, version.status === 1) }];
});
const deploymentHeaderActions = computed<HeaderActionProps[]>(() => {
  if (external.value || !BUTTONS.value['kube:operation:deploy']) return [];
  return [{ label: label('deploy'), type: 'primary', icon: Promotion, disabled: () => !published.value.length, onClick: () => openRelease() }, { label: label('auto_refresh'), icon: Refresh, onClick: refreshDetail }];
});
const versionHeaderActions = computed<HeaderActionProps[]>(() => {
  const actions: HeaderActionProps[] = [];
  if (external.value && BUTTONS.value['kube:application:version']) actions.push({ label: label('sync_external'), icon: Refresh, onClick: syncExternal });
  if (canEditVersion.value) actions.push({ label: label('new_version'), type: 'primary', icon: CirclePlus, onClick: () => openVersionEditor() });
  actions.push({ label: label('compare'), icon: DataAnalysis, disabled: () => !compareFrom.value || !compareTo.value || compareFrom.value === compareTo.value, onClick: compareVersions });
  return actions;
});
const editorVisible=ref(false); const editorSnapshot=ref<ClusterServiceVersionDetail>(); const editingDraft=ref(false);
const upgradeVisible = ref(false);
const upgradeDeployment = ref<ClusterServiceDeployment>();
function openUpgrade(row: ClusterServiceDeployment) {
  upgradeDeployment.value = row;
  upgradeVisible.value = true;
}
const releaseVisible=ref(false); const releaseDeployment=ref<ClusterServiceDeployment>();
const yamlVisible=ref(false); const yaml=ref('');
const compareFrom=ref(''); const compareTo=ref(''); const compareVisible=ref(false); const differences=ref<ClusterServiceResourceDifference[]>([]);
const runtimeDeploymentId=ref('');
const externalResource=ref<Row>();
/** 运行时资源表将部署实例作为 ProTable 搜索项渲染。 */
const renderDeploymentSearch = ({ searchParam }: SearchRenderScope) => h(ElSelect, {
  modelValue: String(searchParam.deployment || runtimeDeploymentId.value),
  placeholder: label('deployments'),
  clearable: false,
  'onUpdate:modelValue': (value: string) => {
    searchParam.deployment = value;
    runtimeDeploymentId.value = value;
  },
}, () => detail.value?.deployments.map(item => h(ElOption, {
  key: item.id,
  label: [scope.label(item), item.namespace].filter(Boolean).join(' / ') || '—',
  value: item.id,
})) ?? []);
watch(formVisible, opened => {
  if (opened) return;
  formRevision++;
  invalidatePreview();
  form.manifest_content_secret = '';
}, { flush: 'sync' });
watch(detailVisible, opened => {
  if (!opened) detailRevision++;
}, { flush: 'sync' });
watch([active,runtimeDeploymentId],async(_, __, onCleanup)=> {
  let cancelled = false;
  onCleanup(() => { cancelled = true; });
  externalResource.value=undefined;
  const id=detail.value?.deployments.find(item=>item.id===runtimeDeploymentId.value)?.source_resource_id;
  if (active.value !== 'runtime' || !id) return;
  const resource = await resourceInfoService.GetResourceInfo({ id });
  if (!cancelled) externalResource.value = resource as unknown as Row;
});
async function syncExternal() {
  const id=detail.value?.application?.id;
  if(!id)return;
  saving.value=true;
  try {await api.SyncDiscoveredClusterService({id});await refreshDetail();}
  finally {saving.value=false;}
}

const runtimeConfig=computed(()=> {
  const deployment=detail.value?.deployments.find(item=>item.id===runtimeDeploymentId.value);
  if(!deployment) return undefined;
  return {
    ...resourceInfoTable,
    search: ['deployment', 'keyword', 'kind'],
    searchOnly: ['deployment'],
    searchConfig: {
      ...(resourceInfoTable.searchConfig ?? {}),
      deployment: { label: label('deployments'), key: 'deployment', order: 1, defaultValue: runtimeDeploymentId.value, render: renderDeploymentSearch },
    },
    filters: { cluster_id: deployment.cluster_id, namespace: deployment.namespace, application_deployment_id: deployment.id },
  };
});
const historyDeployment=ref(''); const history=ref<ClusterServiceReleaseRecord[]>([]); const historyVisible=ref(false); const releaseItems=ref<ClusterServiceReleaseItem[]>([]);
onMounted(async () => {
  await scope.load();
  if (table.value) table.value.pageable.page_size = 20;
  await load();
  if (props.initialApplicationId) await openDetail(props.initialApplicationId);
});
async function requestApplications(params: { tenant_project_tree_value?: string; keyword?: string; page_num: number; page_size: number }) {
  const { tenant_project_tree_value, keyword = '', page_num, page_size } = params;
  const response = await api.PageClusterService({ ...scope.normalize(tenant_project_tree_value), keyword, page_num, page_size });
  return { data: { list: response.applications ?? [], total: Number(response.total ?? 0) } };
}
async function load() { await table.value?.getTableList(); }
function openForm(importing: boolean,row?: ClusterService) { formRevision++; importMode.value=importing; Object.assign(form,{id:row?.id??'',tenant_id:row?.tenant_id??'',project_id:row?.project_id??'',code:row?.code??'',name:row?.name??'',remark:row?.remark??'',status:row?.status??1,initial_version:importing?'v1.0.0':'',manifest_content_secret:''}); owner.value=row?`${row.tenant_id}:${row.project_id}`:owners.value[0]?.value??''; invalidatePreview(); formVisible.value=true; }
function invalidatePreview() {
  fileRevision++;
  importPreview.value = [];
  previewVisible.value = false;
}
async function readFile(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0];
  if (!file) return;
  invalidatePreview();
  const revision = fileRevision;
  const contents = await file.text();
  if (revision !== fileRevision || !formVisible.value) return;
  // 文件读取期间可能对旧内容发起了预览。
  invalidatePreview();
  form.manifest_content_secret = contents;
}
/** 仅展示当前导入内容的预览，返回后保留表单和校验结果。 */
async function previewManifest() {
  const revision = fileRevision;
  const manifest = form.manifest_content_secret;
  const response = await api.PreviewClusterServiceManifest({ manifest_content_secret: manifest });
  if (revision !== fileRevision || !formVisible.value || manifest !== form.manifest_content_secret) return;
  importPreview.value = response.resources ?? [];
  previewVisible.value = true;
}
async function saveForm() {
  const [tenantId, projectId] = owner.value.split(':');
  if (!tenantId || !projectId || saving.value || !formVisible.value || !BUTTONS.value['kube:application:save']) return;
  if (importMode.value && !importPreview.value.length) return;
  const revision = formRevision;
  const previousDetail = detailRevision;
  saving.value = true;
  try {
    const created = await api.SaveClusterService({ ...form, tenant_id: tenantId, project_id: projectId });
    const current = revision === formRevision;
    if (current) formVisible.value = false;
    const closedRevision = formRevision;
    await load();
    if (current && closedRevision === formRevision && previousDetail === detailRevision) await openDetail(created.id);
  } finally {
    saving.value = false;
  }
}
async function remove(row: ClusterService) {
  await confirmAction(row.name, { title: label('delete_confirm') }).then(async () => {
    if (!BUTTONS.value['kube:application:delete']) return;
    await api.DeleteClusterService({ id: row.id });
    await load();
  }, handleConfirmDismissal);
}
async function openDetail(id: string) {
  active.value = 'overview';
  resourceCategory.value = 'all';
  compareFrom.value = '';
  compareTo.value = '';
  if (await loadDetail(id, false)) detailVisible.value = true;
}
async function refreshDetail() {
  const id = detail.value?.application?.id;
  if (id) await loadDetail(id, true);
  await load();
}
async function loadDetail(id: string, keepSelection: boolean) {
  const revision = ++detailRevision;
  const data = applicationDetail(await api.GetClusterService({ id }));
  if (revision !== detailRevision) return false;
  detail.value = data;
  if (!keepSelection || !data.versions.some(item => item.id === resourceVersion.value)) {
    resourceVersion.value = data.versions[0]?.id ?? '';
  }
  if (!keepSelection || !data.deployments.some(item => item.id === historyDeployment.value)) {
    historyDeployment.value = data.deployments[0]?.id ?? '';
  }
  if (!keepSelection || !data.deployments.some(item => item.id === runtimeDeploymentId.value)) {
    runtimeDeploymentId.value = historyDeployment.value;
  }
  await Promise.all([loadResourceVersion(), loadHistory()]);
  return revision === detailRevision;
}
async function loadResourceVersion() {
  const revision = ++versionRevision;
  const id = resourceVersion.value;
  snapshot.value = undefined;
  if (!id) return;
  const digest = detail.value?.versions.find(item => item.id === id)?.digest ?? '';
  const version = await api.GetClusterServiceVersion({ id, expected_digest: digest });
  if (revision === versionRevision && id === resourceVersion.value) snapshot.value = version;
}
async function selectVersion(id: string) {
  resourceVersion.value = id;
  active.value = 'resources';
  await loadResourceVersion();
}
let editorRevision = 0;
async function openVersionEditor(row?: ClusterServiceVersion, edit = false) {
  const revision = ++editorRevision;
  const current = detailRevision;
  const version = row ? await api.GetClusterServiceVersion({ id: row.id, expected_digest: row.digest }) : undefined;
  if (revision !== editorRevision || current !== detailRevision) return;
  editorSnapshot.value = version;
  editingDraft.value = edit;
  editorVisible.value = true;
}
async function publish(row: ClusterServiceVersion) {
  await confirmAction(row.version, { title: label('publish_confirm') }).then(async () => {
    if (!BUTTONS.value['kube:application:version']) return;
    await api.PublishClusterServiceVersion({ id: row.id, expected_digest: row.digest });
    await refreshDetail();
  }, handleConfirmDismissal);
}
async function compareVersions() { differences.value=(await api.CompareClusterServiceVersion({source_id:compareFrom.value,target_id:compareTo.value})).differences??[];compareVisible.value=true; }
function openRelease(row?:ClusterServiceDeployment) {releaseDeployment.value=row;releaseVisible.value=true;}
function versionName(id:string){return detail.value?.versions.find(row=>row.id===id)?.version||'—';}
async function selectHistory(id:string) { historyDeployment.value=id;await loadHistory();active.value='history'; }
async function loadHistory() {
  const revision = ++historyRevision;
  const id = historyDeployment.value;
  history.value = [];
  if (!id) return;
  const response = await api.ListClusterServiceReleases({ deployment_id: id, page_num: 1, page_size: 100 });
  if (revision === historyRevision && id === historyDeployment.value) history.value = response.releases ?? [];
}
function showYaml(value:string){yaml.value=value;yamlVisible.value=true;}
function category(kind:string){if(['Deployment','StatefulSet','DaemonSet','Job','CronJob','Pod','HorizontalPodAutoscaler'].includes(kind))return 'workloads';if(['Service','Ingress','HTTPRoute','NetworkPolicy'].includes(kind))return 'network';if(['ConfigMap','Secret','ServiceAccount'].includes(kind))return 'config';if(['PersistentVolumeClaim'].includes(kind))return 'storage';return 'custom';}
</script>
<style scoped>
.runtime-table{display:flex;flex:1;flex-direction:column;height:440px;min-height:0;}.runtime-table :deep(.table-box),.runtime-table :deep(.table-main){min-height:0;}.applications{height:100%;display:flex;flex-direction:column;gap:12px;min-height:0;}.application-version-table,.release-history-table{margin-top:12px;}.toolbar{margin-block:8px;}
.yaml { margin: 0; padding: 12px; white-space: pre-wrap; background: var(--el-fill-color-light); }
</style>
