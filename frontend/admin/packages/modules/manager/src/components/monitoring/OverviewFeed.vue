<template>
  <section class="overview-panel feed" :class="kind">
    <header>
      <el-icon :size="18"><component :is="isAlert ? Bell : Warning" /></el-icon>
      <h3>{{ title }}</h3>
      <span v-if="!loading && !failed" class="count" :class="{ clear: !total }">{{ total }}</span>
      <el-button link type="primary" :disabled="loading" @click="showAll = true">
        {{ t("manager.kube.overview_view_all") }} <el-icon><ArrowRight /></el-icon>
      </el-button>
    </header>
    <div v-if="loading" v-loading="true" class="state" />
    <div v-else-if="failed" class="state">
      <span>{{ t("common.message.request_error") }}</span>
      <el-button link type="primary" :icon="Refresh" @click="load">{{ t("manager.kube.refresh") }}</el-button>
    </div>
    <div v-else-if="!rows.length" class="state">
      <el-icon :size="22" color="var(--ready)"><CircleCheckFilled /></el-icon>
      {{ isAlert ? t("manager.kube.overview_no_alerts") : t("manager.kube.overview_no_issues") }}
    </div>
    <template v-else>
      <button v-for="item in items" :key="item.id" type="button" class="entry" :class="item.tone" @click="open(item.id)">
        <span class="dot" />
        <span class="entry-body">
          <strong :title="item.name">{{ item.name }}</strong>
          <span :title="item.description">{{ item.description }}</span>
        </span>
        <span class="status">{{ item.status }}</span>
        <el-icon><ArrowRight /></el-icon>
      </button>
    </template>
    <ProDrawer
      v-model="showAll"
      :title="title"
      :size="1320"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
      @closed="load"
    >
      <KubeTable class="no-card" :config="config" />
    </ProDrawer>
    <ProDrawer
      v-model="showDetail"
      :title="title"
      :size="isAlert ? 650 : 1100"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
    >
      <component v-if="detail && config.detailComponent" :is="config.detailComponent" :row="detail" :scope="scope" />
      <el-descriptions direction="horizontal" v-else-if="detail" :column="1" border>
        <el-descriptions-item v-if="scope.label(detail)" :label="scope.scopeLabel.value">{{ scope.label(detail) }}</el-descriptions-item>
        <el-descriptions-item v-for="field in alertFields" :key="field" :label="t(`manager.kube.field.${field}`)">
          {{ enumLabel("alert_record", field, detail[field]) ?? displayValue(detail[field], field) }}
        </el-descriptions-item>
      </el-descriptions>
    </ProDrawer>
  </section>
</template>

<script setup lang="ts">
import { displayValue } from '../shared/display-fields';
import { computed, defineAsyncComponent, onMounted, ref } from "vue";
import { ArrowRight, Bell, CircleCheckFilled, Refresh, Warning } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { withUserNames } from "../../api/manager/admin/v1/display_names";
import { alertRecordTable } from "../alerts/alert_record";
import type { ClusterScope } from "../clusters/cluster-scope";
import { enumLabel } from "../shared/enums";
import ProDrawer from "@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue";
import { resourceInfoTable } from "../resources/resource_info";
import { pageRequest, type Row, type TableConfig } from "../shared/types";

const KubeTable = defineAsyncComponent(() => import("../resources/KubeTable.vue"));
const props = defineProps<{ kind: "alerts" | "issues"; clusterId: string; scope: ClusterScope }>();
const isAlert = props.kind === "alerts";
const title = computed(() => (isAlert ? t("manager.kube.overview_alerts") : t("manager.kube.overview_issues")));
const config: TableConfig = isAlert
  ? { ...alertRecordTable, filters: { cluster_id: props.clusterId, status: 2 } }
  : { ...resourceInfoTable, filters: { cluster_id: props.clusterId, category: 3, health_statuses: [3, 4, 6] } };
const alertFields = computed(() => [
  "title",
  "severity",
  "name",
  "namespace",
  "reason",
  "message",
  "fired_at",
  "last_observed_at",
  ...(detail.value?.acknowledged_by_name ? ["acknowledged_by_name"] : [])
]);
const loading = ref(true);
const failed = ref(false);
const total = ref(0);
const rows = ref<Row[]>([]);
const showAll = ref(false);
const showDetail = ref(false);
const detail = ref<Row>();
const items = computed(() =>
  rows.value.map(row => {
    const code = Number(isAlert ? row.severity : row.health_status);
    const name = isAlert ? row.title || row.rule_name : row.name;
    const target = isAlert ? row.name : row.kind;
    const reason = isAlert ? row.reason : row.health_reason;
    const cluster = props.clusterId ? "" : props.scope.label(row);
    return {
      id: row.id,
      name: String(name || "—"),
      description: [target, reason, cluster, row.namespace].filter(Boolean).join(" · "),
      status: enumLabel(config.title, isAlert ? "severity" : "health_status", code),
      tone: isAlert ? ["info", "info", "warning", "danger"][code] : code === 3 ? "warning" : "danger"
    };
  })
);

/** 摘要和完整列表共用筛选条件，加载失败时不展示正常空态。 */
async function load() {
  loading.value = true;
  failed.value = false;
  try {
    const result = await config.page(pageRequest({ ...config.filters, page_size: 5 }));
    rows.value = result.items;
    total.value = result.total;
  } catch {
    rows.value = [];
    failed.value = true;
  } finally {
    loading.value = false;
  }
}

/** 按列表原有的详情接口取数，工作负载复用资源详情及其权限判断。 */
async function open(id: string) {
  try {
    const row = await config.get(id);
    detail.value = isAlert ? (await withUserNames([row]))[0] : row;
    showDetail.value = true;
  } catch {
    // 请求层已展示错误，详情请求失败时保留当前列表。
  }
}

onMounted(load);
</script>

<style scoped>
.feed {
  display: flex;
  flex-direction: column;
}
.alerts {
  --accent: var(--el-color-warning);
}
.issues {
  --accent: var(--el-color-danger);
}
header,
.entry,
.state {
  display: flex;
  gap: 10px;
  align-items: center;
}
header {
  padding: 12px 18px;
  color: var(--accent);
  border-bottom: 1px solid var(--el-border-color-lighter);
}
h3 {
  margin: 0;
  font-size: 15px;
  color: var(--el-text-color-primary);
}
header .el-button {
  margin-left: auto;
  font-size: 13px;
}
.count,
.status {
  padding: 3px 8px;
  font-size: 12px;
  font-weight: 500;
  line-height: 1.25;
  color: var(--accent);
  background: color-mix(in srgb, var(--accent) 11%, transparent);
  border-radius: 5px;
}
.count {
  border-radius: 12px;
}
.clear {
  --accent: var(--ready);
}
.state {
  flex: 1;
  justify-content: center;
  min-height: 98px;
  font-size: 14px;
  color: var(--el-text-color-regular);
}
.entry {
  width: 100%;
  padding: 12px 18px;
  font: inherit;
  color: var(--el-text-color-secondary);
  text-align: left;
  cursor: pointer;
  background: transparent;
  border: none;
}
.entry + .entry {
  border-top: 1px solid var(--el-border-color-lighter);
}
.entry:hover,
.entry:focus-visible {
  background: var(--el-fill-color-lighter);
}
.entry:hover strong {
  color: var(--el-color-primary);
}
.info {
  --accent: var(--el-color-primary);
}
.warning {
  --accent: var(--el-color-warning);
}
.danger {
  --accent: var(--el-color-danger);
}
.dot {
  flex-shrink: 0;
  width: 7px;
  height: 7px;
  background: var(--accent);
  border-radius: 50%;
}
.entry-body {
  display: grid;
  flex: 1;
  gap: 5px;
  min-width: 0;
  font-size: 12px;
  line-height: 1.35;
}
.entry-body > * {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.entry-body strong {
  font-size: 14px;
  font-weight: 500;
  color: var(--el-text-color-primary);
}
</style>
