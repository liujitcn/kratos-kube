<template>
  <el-card shadow="never" v-loading="loading" class="topology-card">
    <SearchForm :columns="[{ prop: 'cluster', label: scope.scopeLabel.value }, { prop: 'resource', label: t('manager.kube.field.name') }]" :search-col="2" :search="() => {}" :reset="() => {}" :show-operation="false">
      <template #cluster><ClusterScopeSelect v-model="clusterId" :scope="scope" @change="changeCluster" /></template>
      <template #resource>
        <el-select v-model="selected" filterable remote :remote-method="find" :placeholder="t('manager.kube.field.name')" @change="loadRelated">
          <el-option v-for="item in candidates" :key="item.id" :value="item.id" :label="`${scope.label(item)} / ${item.namespace || '—'} / ${item.kind} ${item.name}`" />
        </el-select>
      </template>
    </SearchForm>
    <el-empty v-if="!root" />
    <div v-else class="topology">
      <div class="node root" @click="open(root)"><strong>{{ root.kind }}</strong><span>{{ root.name }}</span><small>{{ root.namespace || '—' }}</small></div>
      <div v-if="related.length" class="connector">↓</div>
      <div class="nodes">
        <div v-for="item in related" :key="item.id" class="node" :class="{ danger: [3,4,6].includes(Number(item.health_status)) }" @click="open(item)">
          <strong>{{ item.kind }}</strong><span>{{ item.name }}</span><small>{{ item.namespace || '—' }}</small>
        </div>
      </div>
      <el-empty v-if="!loading && !related.length" :description="t('manager.kube.no_relations')" />
      <div v-if="total > related.length"><el-button @click="nextPage">{{ t('manager.kube.load_more') }}</el-button></div>
    </div>
    <ProDrawer
      v-model="visible"
      :title="t('common.action.detail')"
      :size="1100"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
    >
      <ResourceDetail v-if="detail" :row="detail" :scope="scope" />
    </ProDrawer>
  </el-card>
</template>
<script setup lang="ts">
import SearchForm from "@liujitcn/kratos-admin-core/components/SearchForm/index.vue";
import { onMounted, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { resourceInfoService } from '../../../api/manager/admin/v1/resource_info';
import ProDrawer from '@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue';
import ResourceDetail from '../../../components/resources/ResourceDetail.vue';
import ClusterScopeSelect from '../../../components/clusters/ClusterScopeSelect.vue';
import { useClusterScope } from '../../../components/clusters/cluster-scope';
import { pageRequest, type Row } from '../../../components/shared/types';
import type { ResourceInfo } from '../../../rpc/manager/admin/v1/resource_info';
defineOptions({ name: 'KubeTopology' });
const selected = ref('');
const clusterId = ref('');
const scope = useClusterScope();
const candidates = ref<ResourceInfo[]>([]);
const root = ref<ResourceInfo>();
const related = ref<ResourceInfo[]>([]);
const total = ref(0);
const loading = ref(false);
const visible = ref(false);
const detail = ref<Row>();
let generation = 0;
let page = 1;
let searchGeneration = 0;
async function find(keyword = '') {
  const current = ++searchGeneration;
  const result = await resourceInfoService.PageResourceInfo(pageRequest({ keyword, cluster_id: clusterId.value, category: 3, page_size: 100 }));
  if (current === searchGeneration) candidates.value = result.resource_infos ?? [];
}
async function changeCluster() {
  generation++;
  loading.value = false;
  selected.value = '';
  root.value = undefined;
  related.value = [];
  total.value = 0;
  candidates.value = [];
  await find();
}
async function loadRelated() {
  const current = ++generation;
  loading.value = true;
  try {
    const row = await resourceInfoService.GetResourceInfo({ id: selected.value });
    const result = await resourceInfoService.PageResourceInfo(pageRequest({cluster_id: row.cluster_id, related_uid: row.uid, page_size: 50}));
    if (current !== generation) return;
    root.value = row; related.value = result.resource_infos ?? []; total.value = Number(result.total ?? 0); page = 1;
  } finally { if (current === generation) loading.value = false; }
}
async function nextPage() {
  if (!root.value || loading.value) return;
  const current = generation;
  const row = root.value;
  loading.value = true;
  try {
    const result = await resourceInfoService.PageResourceInfo(pageRequest({cluster_id: row.cluster_id, related_uid: row.uid, page_size: 50, page_num: page + 1}));
    if (current !== generation) return;
    related.value.push(...(result.resource_infos ?? [])); page++;
  } finally { if (current === generation) loading.value = false; }
}
function open(item: ResourceInfo) { detail.value = item as unknown as Row; visible.value = true; }
onMounted(async () => { await Promise.all([scope.load(), find()]); if (candidates.value[0]) {selected.value = candidates.value[0].id; await loadRelated();} });
</script>
<style scoped>
.topology-card { min-height: 540px; }
.topology { display: grid; place-items: center; padding: 40px 12px; gap: 18px; }
.node { display: grid; gap: 6px; text-align: center; padding: 14px 18px; border: 1px solid var(--el-border-color); border-radius: 8px; cursor: pointer; min-width: 160px; }
.node.root { border-color: var(--el-color-primary); background: var(--el-color-primary-light-9); }
.node.danger { border-color: var(--el-color-danger); }
.node small { color: var(--el-text-color-secondary); }
.nodes { display: flex; flex-wrap: wrap; gap: 20px; justify-content: center; }
.connector { font-size: 28px; color: var(--el-color-primary); }
</style>
