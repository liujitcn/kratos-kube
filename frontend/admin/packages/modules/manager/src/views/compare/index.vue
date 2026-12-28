<template>
  <div class="compare-page">
    <el-card shadow="never" class="compare-toolbar-card admin-page-card">
      <div class="compare-toolbar">
        <SearchForm
          :columns="[{ prop: 'kind', label: t('manager.kube.field.kind') }]"
          :search-col="1"
          :search="() => {}"
          :reset="reset"
          :show-operation="false"
        >
          <template #kind>
            <el-radio-group v-model="kind" @change="reset">
              <el-radio-button value="ConfigMap">ConfigMap</el-radio-button>
              <el-radio-button value="Service">Service</el-radio-button>
            </el-radio-group>
          </template>
        </SearchForm>
        <el-button type="primary" :icon="DataAnalysis" :loading="loading" :disabled="selectors.some(item => !item.id)" @click="compare">
          {{ t("manager.kube.compare_run") }}
        </el-button>
      </div>
    </el-card>
    <el-card shadow="never" class="compare-resources-card admin-page-card">
      <div class="resource-selectors">
        <div class="resource-selector">
          <h3>{{ t("manager.kube.compare_left") }}</h3>
          <ClusterScopeSelect v-model="selectors[0].clusterId" :scope="scope" @change="changeCluster(selectors[0])" />
          <el-select
            v-model="selectors[0].namespace"
            clearable
            filterable
            :placeholder="t('manager.kube.field.namespace')"
            @change="clearSelection(selectors[0])"
          >
            <el-option v-for="namespace in selectors[0].namespaces" :key="namespace" :label="namespace" :value="namespace" />
          </el-select>
          <el-select
            v-model="selectors[0].id"
            filterable
            remote
            :remote-method="keyword => search(selectors[0], keyword)"
            :loading="selectors[0].loading"
            :placeholder="t('manager.kube.compare_left')"
            @visible-change="
              opened => {
                if (opened) search(selectors[0], '');
              }
            "
          >
            <el-option
              v-for="item in selectors[0].items"
              :key="item.id"
              :value="item.id"
              :label="`${scope.label(item)} / ${item.namespace} / ${item.name}`"
            />
          </el-select>
        </div>
        <div class="resource-selector">
          <h3>{{ t("manager.kube.compare_right") }}</h3>
          <ClusterScopeSelect v-model="selectors[1].clusterId" :scope="scope" @change="changeCluster(selectors[1])" />
          <el-select
            v-model="selectors[1].namespace"
            clearable
            filterable
            :placeholder="t('manager.kube.field.namespace')"
            @change="clearSelection(selectors[1])"
          >
            <el-option v-for="namespace in selectors[1].namespaces" :key="namespace" :label="namespace" :value="namespace" />
          </el-select>
          <el-select
            v-model="selectors[1].id"
            filterable
            remote
            :remote-method="keyword => search(selectors[1], keyword)"
            :loading="selectors[1].loading"
            :placeholder="t('manager.kube.compare_right')"
            @visible-change="
              opened => {
                if (opened) search(selectors[1], '');
              }
            "
          >
            <el-option
              v-for="item in selectors[1].items"
              :key="item.id"
              :value="item.id"
              :label="`${scope.label(item)} / ${item.namespace} / ${item.name}`"
            />
          </el-select>
        </div>
      </div>
      <div class="selectors">
        <div v-for="(selector, index) in selectors" :key="index">
          <el-descriptions direction="horizontal" v-if="selector.selected" :column="1" border>
            <el-descriptions-item v-if="scope.label(selector.selected)" :label="scope.scopeLabel.value">{{
              scope.label(selector.selected)
            }}</el-descriptions-item>
            <el-descriptions-item
              v-for="field in ['namespace', 'name'] as const"
              :key="field"
              :label="t(`manager.kube.field.${field}`)"
              >{{ selector.selected[field] }}</el-descriptions-item
            >
          </el-descriptions>
        </div>
      </div>
    </el-card>
    <ProDrawer
      v-model="resultVisible"
      :title="t('manager.kube.compare_differences')"
      :size="1100"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
    >
      <el-tag :type="result.length ? 'warning' : 'success'"
        >{{ t("manager.kube.compare_differences") }} {{ result.length }}</el-tag
      >
      <div class="no-card kube-inline-table">
        <ProTable
          row-key="field"
          :data="result"
          :pagination="false"
          :tool-button="false"
          :columns="[
            { prop: 'field', label: t('manager.kube.compare_field') },
            { prop: 'compare_left', label: t('manager.kube.compare_left') },
            { prop: 'compare_right', label: t('manager.kube.compare_right') },
            { prop: 'status', label: t('manager.kube.field.status') }
          ]"
        >
          <template #compare_left="{ row }">{{ row.left || "—" }}</template>
          <template #compare_right="{ row }">{{ row.right || "—" }}</template>
          <template #status="{ row }">{{ t(`manager.kube.compare_${row.change}`) }}</template>
        </ProTable>
      </div>
    </ProDrawer>
  </div>
</template>
<script setup lang="ts">
import SearchForm from "@liujitcn/kratos-admin-core/components/SearchForm/index.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import { onMounted, reactive, ref, watch } from "vue";
import { DataAnalysis } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import ClusterScopeSelect from "../../components/clusters/ClusterScopeSelect.vue";
import ProDrawer from "@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue";
import { useClusterScope } from "../../components/clusters/cluster-scope";
import { resourceInfoService } from "../../api/manager/admin/v1/resource_info";
import { pageRequest } from "../../components/shared/types";
import type { ResourceInfo, ResourceDifference } from "../../rpc/manager/admin/v1/resource_info";
defineOptions({ name: "KubeCompare" });
interface Selector {
  clusterId: string;
  namespace?: string;
  namespaces: string[];
  namespaceRevision: number;
  id: string;
  items: ResourceInfo[];
  selected?: ResourceInfo;
  loading: boolean;
  revision: number;
}
const kind = ref("ConfigMap");
const scope = useClusterScope();
const selectors = reactive<Selector[]>(
  [0, 1].map(() => ({ clusterId: "", namespaces: [], namespaceRevision: 0, id: "", items: [], loading: false, revision: 0 }))
);
const result = ref<ResourceDifference[]>([]);
const resultVisible = ref(false);
const loading = ref(false);
let comparisons = 0;
/** 清除当前侧的资源选择并使未完成的搜索失效。 */
function clearSelection(selector: Selector) {
  selector.revision++;
  selector.id = "";
  selector.items = [];
  selector.selected = undefined;
  selector.loading = false;
}
async function changeCluster(selector: Selector) {
  selector.namespace = undefined;
  selector.namespaces = [];
  clearSelection(selector);
  const revision = ++selector.namespaceRevision;
  const response = await resourceInfoService.OptionResourceNamespace({ cluster_id: selector.clusterId || "" });
  if (revision === selector.namespaceRevision) selector.namespaces = response.items ?? [];
}
/** 切换资源类型时取消旧的对比和选择。 */
function reset() {
  comparisons++;
  for (const selector of selectors) clearSelection(selector);
  loading.value = false;
}
async function search(selector: Selector, keyword: string) {
  const revision = ++selector.revision;
  selector.loading = true;
  try {
    const response = await resourceInfoService.PageResourceInfo(
      pageRequest({
        kind: kind.value,
        cluster_id: selector.clusterId || "",
        namespace: selector.namespace || undefined,
        keyword,
        page_size: 100
      })
    );
    if (revision === selector.revision) selector.items = response.resource_infos ?? [];
  } finally {
    if (revision === selector.revision) selector.loading = false;
  }
}
watch(
  () => selectors.map(item => item.id),
  () => {
    comparisons++;
    loading.value = false;
    for (const selector of selectors) selector.selected = selector.items.find(item => item.id === selector.id);
  }
);
onMounted(async () => {
  await scope.load();
  await Promise.all(selectors.map(changeCluster));
});
/** 仅在当前选择的资源对比完成后展示差异，空结果也打开抽屉。 */
async function compare() {
  const revision = ++comparisons;
  const [left, right] = selectors;
  loading.value = true;
  try {
    const response = await resourceInfoService.CompareResources({ left_id: left!.id, right_id: right!.id });
    if (revision !== comparisons) return;
    result.value = response.items ?? [];
    resultVisible.value = true;
  } finally {
    if (revision === comparisons) loading.value = false;
  }
}
</script>
<style scoped>
.compare-page {
  display: flex;
  flex-direction: column;
  gap: 12px;
  height: 100%;
  overflow: auto;
}
.selectors {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  margin: 18px 0;
}
.compare-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
}
.compare-toolbar-card :deep(.table-search) {
  flex: 1;
  padding: 0;
  border: 0;
  box-shadow: none;
}
.compare-toolbar :deep(.search-form) {
  flex: 1;
}
.resource-selectors {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}
.resource-selector {
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: 100%;
}
.resource-selector h3 {
  margin: 0;
  font-size: 15px;
}
.resource-selector :deep(.el-select),
.resource-selector :deep(.el-cascader) {
  width: 100%;
}
</style>
