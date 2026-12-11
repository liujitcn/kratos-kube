<template>
  <div class="applications" v-loading="loading">
    <el-space wrap class="toolbar">
      <ClusterScopeSelect v-model="scopeValue" :scope="scope" project @change="search" />
      <el-input v-model="keyword" :placeholder="label('search')" clearable @keyup.enter="search" @clear="search" />
      <el-button @click="search">{{ t('common.action.search') }}</el-button>
      <el-button v-if="BUTTONS['kube:application:save']" type="primary" @click="openForm(false)">{{ label('create') }}</el-button>
      <el-button v-if="BUTTONS['kube:application:save']" @click="openForm(true)">{{ label('import_yaml') }}</el-button>
    </el-space>
    <el-table :data="applications" border height="100%">
      <el-table-column :label="label('project')" min-width="160"><template #default="{ row }">{{ scope.label(row) }}</template></el-table-column>
      <el-table-column prop="name" :label="label('name')" min-width="160" />
      <el-table-column prop="code" :label="label('code')" min-width="130" />
      <el-table-column :label="label('source')" min-width="110"><template #default="{row}">{{ label(`source_${row.source}`) }}</template></el-table-column>
      <el-table-column prop="latest_version" :label="label('latest_version')" min-width="110" />
      <el-table-column prop="deployment_count" :label="label('deployments')" width="110" />
      <el-table-column :label="label('status')" width="100"><template #default="{ row }"><el-tag :type="row.status === 1 ? 'success' : 'info'">{{ label(row.status === 1 ? 'active' : 'inactive') }}</el-tag></template></el-table-column>
      <el-table-column :label="t('common.field.action')" min-width="220" fixed="right"><template #default="{ row }"><el-button type="primary" link @click="openDetail(row.id)">{{ t('common.action.detail') }}</el-button><el-button v-if="BUTTONS['kube:application:save']" link type="primary" @click="openForm(false,row as ClusterService)">{{ t('common.action.edit') }}</el-button><el-button v-if="BUTTONS['kube:application:delete']" link type="danger" @click="remove(row as ClusterService)">{{ t('common.action.delete') }}</el-button></template></el-table-column>
    </el-table>
    <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" layout="total, sizes, prev, pager, next" :page-sizes="[10,20,50,100]" @change="load" />
    <el-dialog v-model="formVisible" :title="label(form.id ? 'edit' : importMode ? 'import_yaml' : 'create')" width="min(820px, 95vw)" destroy-on-close>
      <el-form label-position="top" :disabled="saving">
        <el-form-item :label="label('project')" required><el-select v-model="owner" :disabled="Boolean(form.id)" filterable style="width:100%"><el-option v-for="item in owners" :key="item.value" :label="item.label" :value="item.value" /></el-select></el-form-item>
        <el-form-item :label="label('name')" required><el-input v-model="form.name" maxlength="100" /></el-form-item>
        <el-form-item :label="label('code')" required><el-input v-model="form.code" maxlength="64" /></el-form-item>
        <el-form-item :label="label('remark')"><el-input v-model="form.remark" type="textarea" maxlength="500" /></el-form-item>
        <el-form-item :label="label('status')"><el-radio-group v-model="form.status"><el-radio :value="1">{{ label('active') }}</el-radio><el-radio :value="2">{{ label('inactive') }}</el-radio></el-radio-group></el-form-item>
        <template v-if="importMode">
          <el-form-item :label="label('version')" required><el-input v-model="form.initial_version" /></el-form-item>
          <el-form-item label="YAML" required><input type="file" accept=".yaml,.yml,.json" @change="readFile" /><el-input v-model="form.manifest_content_secret" type="textarea" :rows="10" spellcheck="false" @input="importPreview=[]" /></el-form-item>
          <el-button :disabled="!form.manifest_content_secret" @click="previewManifest">{{ label('preview') }}</el-button>
          <el-table v-if="importPreview.length" :data="importPreview" border><el-table-column prop="kind" :label="label('kind')" /><el-table-column prop="name" :label="label('name')" /><el-table-column prop="api_version" label="API Version" /></el-table>
        </template>
      </el-form>
      <template #footer><el-button @click="formVisible=false">{{ t('common.action.cancel') }}</el-button><el-button type="primary" :loading="saving" :disabled="!owner || !form.name || !form.code || (importMode && (!form.initial_version || !importPreview.length))" @click="saveForm">{{ t('common.action.save') }}</el-button></template>
    </el-dialog>
    <el-dialog v-model="detailVisible" :title="detail?.application?.name" width="min(1200px, 96vw)" destroy-on-close>
      <el-tabs v-if="detail?.application" v-model="active">
        <el-tab-pane :label="label('overview')" name="overview">
          <el-alert v-if="external" :title="label('external_hint')" type="info" :closable="false" />
          <el-descriptions :column="2" border>
            <el-descriptions-item :label="label('name')">{{ detail.application.name }}</el-descriptions-item><el-descriptions-item :label="label('code')">{{ detail.application.code }}</el-descriptions-item>
            <el-descriptions-item :label="label('project')">{{ scope.label(detail.application) }}</el-descriptions-item><el-descriptions-item :label="label('latest_version')">{{ detail.application.latest_version || '—' }}</el-descriptions-item>
            <el-descriptions-item :label="label('deployments')">{{ detail.application.deployment_count }}</el-descriptions-item><el-descriptions-item :label="label('remark')">{{ detail.application.remark }}</el-descriptions-item>
          </el-descriptions>
          <el-space class="toolbar"><el-button v-if="!external && BUTTONS['kube:application:version']" type="primary" @click="openVersionEditor()">{{ label('new_version') }}</el-button><el-button v-if="!external && BUTTONS['kube:operation:deploy']" :disabled="!published.length" @click="openRelease()">{{ label('deploy') }}</el-button></el-space>
        </el-tab-pane>
        <el-tab-pane :label="label('resources')" name="resources">
          <el-space wrap class="toolbar"><el-select v-model="resourceVersion" :placeholder="label('version')" style="width:220px" @change="loadResourceVersion"><el-option v-for="item in detail.versions" :key="item.id" :label="item.version" :value="item.id" /></el-select><el-button v-if="!external && BUTTONS['kube:application:version'] && snapshot?.version" @click="openVersionEditor(snapshot.version, snapshot.version.status === 1)">{{ label(snapshot.version.status === 1 ? 'edit_draft' : 'copy_version') }}</el-button></el-space>
          <el-tabs v-model="resourceCategory"><el-tab-pane v-for="item in categories" :key="item" :label="label(item)" :name="item" /></el-tabs>
          <el-table :data="filteredResources" border><el-table-column prop="kind" :label="label('kind')" width="180" /><el-table-column prop="name" :label="label('name')" /><el-table-column prop="api_version" label="API Version" /><el-table-column :label="t('common.field.action')" width="120"><template #default="{ row }"><el-button type="primary" link @click="showYaml(row.manifest)">YAML</el-button></template></el-table-column></el-table>
        </el-tab-pane>
        <el-tab-pane :label="label('versions')" name="versions">
          <el-button v-if="external && BUTTONS['kube:application:version']" :loading="saving" @click="syncExternal">{{ label('sync_external') }}</el-button>
          <el-space wrap class="toolbar"><el-button v-if="!external && BUTTONS['kube:application:version']" type="primary" @click="openVersionEditor()">{{ label('new_version') }}</el-button><el-select v-model="compareFrom" :placeholder="label('source_version')" style="width:180px"><el-option v-for="item in detail.versions" :key="item.id" :label="item.version" :value="item.id" /></el-select><el-select v-model="compareTo" :placeholder="label('target_version')" style="width:180px"><el-option v-for="item in detail.versions" :key="item.id" :label="item.version" :value="item.id" /></el-select><el-button :disabled="!compareFrom || !compareTo || compareFrom === compareTo" @click="compareVersions">{{ label('compare') }}</el-button></el-space>
          <el-table :data="detail.versions" border><el-table-column prop="version" :label="label('version')" width="140" /><el-table-column prop="remark" :label="label('remark')" /><el-table-column :label="label('status')" width="120"><template #default="{ row }"><el-tag :type="row.status===2?'success':'info'">{{ label(row.status===2?'published':'draft') }}</el-tag></template></el-table-column><el-table-column prop="created_at" :label="label('created_at')" min-width="190" /><el-table-column :label="t('common.field.action')" width="270"><template #default="{ row }"><el-button link type="primary" @click="selectVersion(row.id)">{{ label('resources') }}</el-button><el-button v-if="!external && BUTTONS['kube:application:version']" link type="primary" @click="openVersionEditor(row as ClusterServiceVersion,row.status===1)">{{ label(row.status===1?'edit_draft':'copy_version') }}</el-button><el-button v-if="!external && BUTTONS['kube:application:version'] && row.status===1" link type="success" @click="publish(row as ClusterServiceVersion)">{{ label('publish') }}</el-button></template></el-table-column></el-table>
        </el-tab-pane>
        <el-tab-pane :label="label('deployments')" name="deployments">
          <el-space class="toolbar"><el-button v-if="!external && BUTTONS['kube:operation:deploy']" type="primary" :disabled="!published.length" @click="openRelease()">{{ label('deploy') }}</el-button></el-space>
          <el-table :data="detail.deployments" border><el-table-column :label="label('cluster')"><template #default="{ row }">{{ scope.label({cluster_id:row.cluster_id}) }}</template></el-table-column><el-table-column prop="namespace" :label="label('namespace')" /><el-table-column :label="label('current_version')"><template #default="{ row }">{{ versionName(row.current_version_id) }}</template></el-table-column><el-table-column :label="label('desired_version')"><template #default="{ row }">{{ versionName(row.desired_version_id) }}</template></el-table-column><el-table-column :label="label('status')"><template #default="{ row }"><el-tag>{{ label(`deployment_status_${row.status}`) }}</el-tag></template></el-table-column><el-table-column :label="t('common.field.action')" min-width="290"><template #default="{ row }"><el-button link type="primary" @click="runtimeDeploymentId=row.id;active='runtime'">{{ label('runtime_resources') }}</el-button><el-button v-if="!external && BUTTONS['kube:operation:deploy'] && row.status!==6" link type="primary" @click="openRelease(row as ClusterServiceDeployment)">{{ label('release') }}</el-button><el-button link @click="selectHistory(row.id)">{{ label('release_history') }}</el-button></template></el-table-column></el-table>
        </el-tab-pane>
        <el-tab-pane :label="label('runtime_resources')" name="runtime" lazy>
          <el-select v-model="runtimeDeploymentId" :placeholder="label('deployments')" style="width:320px" class="toolbar">
            <el-option v-for="item in detail.deployments" :key="item.id" :label="`${scope.label({cluster_id:item.cluster_id})} / ${item.namespace}`" :value="item.id" />
          </el-select>
          <ResourceDetail v-if="active === 'runtime' && external && externalResource" :key="externalResource.id" :row="externalResource" />
          <div v-else-if="active === 'runtime' && runtimeConfig && !external" class="runtime-table">
            <KubeTable :key="runtimeDeploymentId" :config="runtimeConfig" />
          </div>
          <el-empty v-else-if="active === 'runtime'" />
        </el-tab-pane>
        <el-tab-pane :label="label('release_history')" name="history">
          <el-select v-model="historyDeployment" :placeholder="label('deployments')" style="width:320px" @change="loadHistory"><el-option v-for="item in detail.deployments" :key="item.id" :label="`${scope.label({cluster_id:item.cluster_id})} / ${item.namespace}`" :value="item.id" /></el-select>
          <el-table :data="history" border class="toolbar"><el-table-column :label="label('version')"><template #default="{ row }">{{ versionName(row.application_version_id) }}</template></el-table-column><el-table-column :label="label('action')"><template #default="{ row }">{{ label(row.action) }}</template></el-table-column><el-table-column :label="label('status')"><template #default="{ row }">{{ enumLabel('operation_record','status',row.status) }}</template></el-table-column><el-table-column prop="created_at" :label="label('created_at')" min-width="180" /><el-table-column prop="error_message" :label="label('message')" /><el-table-column :label="t('common.field.action')"><template #default="{row}"><el-button link type="primary" @click="releaseItems=row.items; historyVisible=true">{{ t('common.action.detail') }}</el-button></template></el-table-column></el-table>
        </el-tab-pane>
      </el-tabs>
    </el-dialog>
    <ApplicationVersionEditor v-if="editorVisible && detail?.application" v-model="editorVisible" :application-id="detail.application.id" :base="editorSnapshot" :edit="editingDraft" @saved="refreshDetail" />
    <ApplicationReleaseDialog v-if="releaseVisible && detail?.application" v-model="releaseVisible" :application-id="detail.application.id" :clusters="scope.clusters.value.filter(row=>row.tenant_id===detail?.application?.tenant_id)" :versions="detail.versions" :deployment="releaseDeployment" @released="refreshDetail" />
    <el-dialog v-model="yamlVisible" title="YAML" width="min(900px, 95vw)"><pre class="yaml">{{ yaml }}</pre></el-dialog>
    <el-dialog v-model="compareVisible" :title="label('compare')" width="min(1000px, 95vw)"><el-table :data="differences" border><el-table-column :label="label('kind')"><template #default="{row}">{{ (row.target || row.source)?.kind }}</template></el-table-column><el-table-column :label="label('name')"><template #default="{row}">{{ (row.target || row.source)?.name }}</template></el-table-column><el-table-column :label="label('action')"><template #default="{row}">{{ label(row.change) }}</template></el-table-column><el-table-column :label="label('source_version')"><template #default="{row}"><el-button v-if="row.source" link @click="showYaml(row.source.manifest)">YAML</el-button></template></el-table-column><el-table-column :label="label('target_version')"><template #default="{row}"><el-button v-if="row.target" link @click="showYaml(row.target.manifest)">YAML</el-button></template></el-table-column></el-table></el-dialog>
    <el-dialog v-model="historyVisible" :title="label('release_history')" width="min(850px, 95vw)"><el-table :data="releaseItems" border><el-table-column prop="kind" :label="label('kind')" /><el-table-column prop="name" :label="label('name')" /><el-table-column prop="action" :label="label('action')" /><el-table-column prop="status" :label="label('status')" /><el-table-column prop="message" :label="label('message')" /></el-table></el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { ElMessageBox } from 'element-plus';
import { t } from '@liujitcn/kratos-admin-core';
import { useAuthButtons } from '@liujitcn/kratos-admin-core/auth';
import { useTenantScope } from '@liujitcn/kratos-admin-core/tenant';
import ClusterScopeSelect from './ClusterScopeSelect.vue';
import KubeTable from './KubeTable.vue';
import { resourceInfoTable } from './resource_info';
import ResourceDetail from './ResourceDetail.vue';
import type { Row } from './types';
import { resourceInfoService } from '../../api/manager/admin/v1/resource_info';
import { useClusterScope } from './cluster-scope';
import { enumLabel } from './enums';
import ApplicationVersionEditor from './ApplicationVersionEditor.vue';
import ApplicationReleaseDialog from './ApplicationReleaseDialog.vue';
import { clusterServiceService as api } from '../../api/manager/admin/v1/cluster_service';
import type { ClusterService, ClusterServiceDeployment, ClusterServiceDetail, ClusterServiceReleaseItem, ClusterServiceReleaseRecord, ClusterServiceResource, ClusterServiceResourceDifference, ClusterServiceVersion, ClusterServiceVersionDetail, SaveClusterServiceRequest } from '../../rpc/manager/admin/v1/cluster_service';
const props=defineProps<{initialApplicationId?:string}>();
const label = (key: string) => t(`manager.kube.application.${key}`);
const { BUTTONS } = useAuthButtons();
const scope = useClusterScope();
const tenant = useTenantScope();
const owners = computed(() => scope.projectSelections().map(row => { const tenantId=String(row.tenant_id || tenant.currentTenantId.value || ''); const projectId=String(row.project_id); return {value:`${tenantId}:${projectId}`,label:scope.label({tenant_id:tenantId,project_id:projectId})}; }));
const owner = ref('');
const scopeValue=ref(''); const keyword=ref(''); const page=ref(1); const pageSize=ref(20); const total=ref(0); const loading=ref(false);
const applications=ref<ClusterService[]>([]);
const formVisible=ref(false); const importMode=ref(false); const saving=ref(false);
const form=reactive<SaveClusterServiceRequest>({id:'',tenant_id:'',project_id:'',code:'',name:'',remark:'',status:1,initial_version:'',manifest_content_secret:''});
const importPreview=ref<ClusterServiceResource[]>([]);
const detailVisible=ref(false); const detail=ref<ClusterServiceDetail>(); const active=ref('overview');
const external=computed(()=>['helm','gitops','observed'].includes(detail.value?.application?.source??''));
const published=computed(()=>detail.value?.versions.filter(item=>item.status===2) ?? []);
const resourceVersion=ref(''); const snapshot=ref<ClusterServiceVersionDetail>(); const resourceCategory=ref('all');
const categories=['all','workloads','network','config','storage','custom'];
const filteredResources=computed(()=> (snapshot.value?.resources ?? []).filter(row => resourceCategory.value==='all' || category(row.kind)===resourceCategory.value));
const editorVisible=ref(false); const editorSnapshot=ref<ClusterServiceVersionDetail>(); const editingDraft=ref(false);
const releaseVisible=ref(false); const releaseDeployment=ref<ClusterServiceDeployment>();
const yamlVisible=ref(false); const yaml=ref('');
const compareFrom=ref(''); const compareTo=ref(''); const compareVisible=ref(false); const differences=ref<ClusterServiceResourceDifference[]>([]);
const runtimeDeploymentId=ref('');
const externalResource=ref<Row>();
watch([active,runtimeDeploymentId],async()=> {
  externalResource.value=undefined;
  const id=detail.value?.deployments.find(item=>item.id===runtimeDeploymentId.value)?.source_resource_id;
  if(active.value==='runtime'&&id) externalResource.value=await resourceInfoService.GetResourceInfo({id}) as unknown as Row;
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
  return {...resourceInfoTable, search:['keyword','kind'], filters:{cluster_id:deployment.cluster_id,namespace:deployment.namespace,application_deployment_id:deployment.id}};
});
const historyDeployment=ref(''); const history=ref<ClusterServiceReleaseRecord[]>([]); const historyVisible=ref(false); const releaseItems=ref<ClusterServiceReleaseItem[]>([]);
onMounted(async()=> { await scope.load(); await load(); if(props.initialApplicationId)await openDetail(props.initialApplicationId); });
async function load() { loading.value=true; try { const selected=scope.normalize(scopeValue.value); const response=await api.PageClusterService({...selected,keyword:keyword.value,page_num:page.value,page_size:pageSize.value}); applications.value=response.applications ?? []; total.value=Number(response.total ?? 0); } finally { loading.value=false; } }
function search() { page.value=1; void load(); }
function openForm(importing: boolean,row?: ClusterService) { importMode.value=importing; Object.assign(form,{id:row?.id??'',tenant_id:row?.tenant_id??'',project_id:row?.project_id??'',code:row?.code??'',name:row?.name??'',remark:row?.remark??'',status:row?.status??1,initial_version:importing?'v1.0.0':'',manifest_content_secret:''}); owner.value=row?`${row.tenant_id}:${row.project_id}`:owners.value[0]?.value??''; importPreview.value=[]; formVisible.value=true; }
async function readFile(event: Event) { const file=(event.target as HTMLInputElement).files?.[0]; if(file) { form.manifest_content_secret=await file.text(); importPreview.value=[]; } }
async function previewManifest() { importPreview.value=(await api.PreviewClusterServiceManifest({manifest_content_secret:form.manifest_content_secret})).resources ?? []; }
async function saveForm() { const [tenantId,projectId]=owner.value.split(':'); if(!tenantId||!projectId)return; saving.value=true; try { const created=await api.SaveClusterService({...form,tenant_id:tenantId,project_id:projectId}); formVisible.value=false; await load(); await openDetail(created.id); } finally { saving.value=false; form.manifest_content_secret=''; } }
async function remove(row:ClusterService) { await ElMessageBox.confirm(row.name,label('delete_confirm'),{type:'warning'}); await api.DeleteClusterService({id:row.id}); await load(); }
async function openDetail(id:string) { detail.value=await api.GetClusterService({id}); active.value='overview'; resourceVersion.value=detail.value.versions[0]?.id??''; historyDeployment.value=detail.value.deployments[0]?.id??''; runtimeDeploymentId.value=historyDeployment.value; compareFrom.value='';compareTo.value=''; await loadResourceVersion(); await loadHistory();detailVisible.value=true; }
async function refreshDetail() { const id=detail.value?.application?.id; if(id) {detail.value=await api.GetClusterService({id}); if(!resourceVersion.value) resourceVersion.value=detail.value.versions[0]?.id??''; if(!historyDeployment.value)historyDeployment.value=detail.value.deployments[0]?.id??'';if(!runtimeDeploymentId.value)runtimeDeploymentId.value=historyDeployment.value;await loadResourceVersion();await loadHistory();} await load(); }
async function loadResourceVersion() { snapshot.value=resourceVersion.value?await api.GetClusterServiceVersion({id:resourceVersion.value,expected_digest:''}):undefined; }
async function selectVersion(id:string) { resourceVersion.value=id;await loadResourceVersion();active.value='resources'; }
async function openVersionEditor(row?:ClusterServiceVersion,edit=false) { editorSnapshot.value=row?await api.GetClusterServiceVersion({id:row.id,expected_digest:''}):undefined;editingDraft.value=edit;editorVisible.value=true; }
async function publish(row:ClusterServiceVersion) { await ElMessageBox.confirm(row.version,label('publish_confirm'),{type:'warning'}); await api.PublishClusterServiceVersion({id:row.id,expected_digest:row.digest});await refreshDetail(); }
async function compareVersions() { differences.value=(await api.CompareClusterServiceVersion({source_id:compareFrom.value,target_id:compareTo.value})).differences??[];compareVisible.value=true; }
function openRelease(row?:ClusterServiceDeployment) {releaseDeployment.value=row;releaseVisible.value=true;}
function versionName(id:string){return detail.value?.versions.find(row=>row.id===id)?.version||'—';}
async function selectHistory(id:string) { historyDeployment.value=id;await loadHistory();active.value='history'; }
async function loadHistory() {history.value=historyDeployment.value?(await api.ListClusterServiceReleases({deployment_id:historyDeployment.value,page_num:1,page_size:100})).releases??[]:[];}
function showYaml(value:string){yaml.value=value;yamlVisible.value=true;}
function category(kind:string){if(['Deployment','StatefulSet','DaemonSet','Job','CronJob','Pod','HorizontalPodAutoscaler'].includes(kind))return 'workloads';if(['Service','Ingress','HTTPRoute','NetworkPolicy'].includes(kind))return 'network';if(['ConfigMap','Secret','ServiceAccount'].includes(kind))return 'config';if(['PersistentVolumeClaim'].includes(kind))return 'storage';return 'custom';}
</script>
<style scoped>
.runtime-table{height:440px;}.applications{height:100%;display:flex;flex-direction:column;gap:12px;min-height:0;}.toolbar{margin-block:8px;}.yaml{max-height:65vh;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere;padding:12px;background:var(--el-fill-color-light);}.el-pagination{justify-content:flex-end;}
</style>
