<template>
  <div v-loading="loading" class="topology-page kube-search-page">
    <SearchForm
      :columns="[
        { prop: 'cluster', label: scope.scopeLabel.value },
        { prop: 'resource', label: t('manager.kube.field.name') }
      ]"
      :search-col="{ xs: 1, sm: 2, md: 3, lg: 3, xl: 3 }"
      :search="loadRelated"
      :reset="resetSearch"
    >
      <template #cluster><ClusterScopeSelect v-model="clusterId" :scope="scope" @change="changeCluster" /></template>
      <template #resource>
        <el-select
          v-model="selected"
          clearable
          filterable
          remote
          :remote-method="find"
          :placeholder="t('manager.kube.field.name')"
          @change="selected ? loadRelated() : resetSearch()"
        >
          <el-option
            v-for="item in candidates"
            :key="item.id"
            :value="item.id"
            :label="`${scope.label(item)} / ${item.namespace || '—'} / ${item.kind} ${item.name}`"
          />
        </el-select>
      </template>
    </SearchForm>
    <el-card shadow="never" class="topology-card admin-page-card">
      <el-empty v-if="!root" />
      <div v-else class="topology">
        <div class="node root" @click="open(root)">
          <strong>{{ root.kind }}</strong><span>{{ root.name }}</span
          ><small>{{ root.namespace || "—" }}</small>
        </div>
        <div v-if="topology?.edges?.length" class="connector">↓</div>
        <div class="nodes">
          <div
            v-for="item in topologyNodes"
            :key="item.uid"
            class="node"
            :class="{ danger: [3, 4, 6].includes(Number(item.health_status)) }"
            @click="openNode(item)"
          >
            <strong>{{ item.kind }}</strong><span>{{ item.name }}</span
            ><small>{{ item.namespace || "—" }}</small>
            <em v-if="edgeLabel(item.uid)">{{ edgeLabel(item.uid) }}</em>
          </div>
        </div>
        <el-alert
          v-if="topology && !topology.coverage?.complete"
          type="warning"
          :closable="false"
          :title="coverageReason(topology.coverage?.limited_by) || t('manager.kube.topology_incomplete')"
        />
        <el-empty v-if="!loading && !topologyNodes.length" :description="t('manager.kube.no_relations')" />
      </div>
    </el-card>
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
  </div>
</template>
<script setup lang="ts">
import SearchForm from "@liujitcn/kratos-admin-core/components/SearchForm/index.vue";
import { computed, onMounted, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { coverageReason } from "../../components/shared/enums";
import { resourceInfoService } from "../../api/manager/admin/v1/resource_info";
import { topologyService } from "../../api/manager/admin/v1/topology";
import ProDrawer from "@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue";
import ResourceDetail from "../../components/resources/ResourceDetail.vue";
import ClusterScopeSelect from "../../components/clusters/ClusterScopeSelect.vue";
import { useClusterScope } from "../../components/clusters/cluster-scope";
import { pageRequest, type Row } from "../../components/shared/types";
import type { ResourceInfo } from "../../rpc/manager/admin/v1/resource_info";
import type { GetTopologyResponse, TopologyNode } from "../../rpc/manager/admin/v1/topology";
defineOptions({ name: "KubeTopology" });
const selected = ref("");
const clusterId = ref("");
const scope = useClusterScope();
const candidates = ref<ResourceInfo[]>([]);
const root = ref<ResourceInfo>();
const topology = ref<GetTopologyResponse>();
const loading = ref(false);
const visible = ref(false);
const detail = ref<Row>();
const topologyNodes = computed(() => (topology.value?.nodes ?? []).filter(item => item.uid !== root.value?.uid));
let generation = 0;
let searchGeneration = 0;
async function find(keyword = "") {
  const current = ++searchGeneration;
  const result = await resourceInfoService.PageResourceInfo(
    pageRequest({ keyword, cluster_id: clusterId.value, category: 3, page_size: 100 })
  );
  if (current === searchGeneration) candidates.value = result.resource_infos ?? [];
}
async function changeCluster() {
  generation++;
  loading.value = false;
  selected.value = "";
  root.value = undefined;
  topology.value = undefined;
  candidates.value = [];
  await find();
}
/** 根据当前资源加载拓扑关系；没有资源时仅清空结果。 */
async function loadRelated() {
  const current = ++generation;
  if (!selected.value) {
    root.value = undefined;
    topology.value = undefined;
    loading.value = false;
    return;
  }
  loading.value = true;
  try {
    const row = await resourceInfoService.GetResourceInfo({ id: selected.value });
    const result = await topologyService.GetTopology({ cluster_id: row.cluster_id, resource_uid: row.uid, max_items: 200 });
    if (current !== generation) return;
    root.value = row;
    topology.value = result;
  } finally {
    if (current === generation) loading.value = false;
  }
}
async function openNode(item: TopologyNode) {
  detail.value = (await resourceInfoService.GetResourceInfo({ id: item.id })) as unknown as Row;
  visible.value = true;
}
/** 无关联边时接口会省略 edges，此时不显示关系标签。 */
function edgeLabel(uid: string) {
  return topology.value?.edges?.find(item => item.to_uid === uid || item.from_uid === uid)?.relation_type || "";
}
function open(item: ResourceInfo) {
  detail.value = item as unknown as Row;
  visible.value = true;
}
/** 重置拓扑搜索条件并重新加载当前集群的资源候选。 */
async function resetSearch() {
  selected.value = "";
  root.value = undefined;
  topology.value = undefined;
  await find();
}
onMounted(async () => {
  await Promise.all([scope.load(), find()]);
  if (candidates.value[0]) {
    selected.value = candidates.value[0].id;
    await loadRelated();
  }
});
</script>
<style scoped>
.topology-page {
  display: flex;
  flex-direction: column;
  gap: 12px;
  height: 100%;
  overflow: auto;
}
.topology-card {
  min-height: 540px;
}
.topology-card :deep(.el-card__body) {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}
.topology {
  box-sizing: border-box;
  display: grid;
  flex: 1;
  gap: 18px;
  place-items: center;
  width: 100%;
  padding: 40px 12px;
}
.node {
  box-sizing: border-box;
  display: grid;
  gap: 6px;
  width: min(100%, 360px);
  padding: 14px 18px;
  text-align: center;
  overflow-wrap: anywhere;
  cursor: pointer;
  border: 1px solid var(--el-border-color);
  border-radius: 8px;
}
.node.root {
  background: var(--el-color-primary-light-9);
  border-color: var(--el-color-primary);
}
.node.danger {
  border-color: var(--el-color-danger);
}
.node small {
  color: var(--el-text-color-secondary);
}
.nodes {
  display: flex;
  flex-wrap: wrap;
  gap: 20px;
  justify-content: center;
  width: 100%;
}
.connector {
  font-size: 28px;
  color: var(--el-color-primary);
}
</style>
