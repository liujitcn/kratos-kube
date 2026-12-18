<template>
  <el-card shadow="never" class="insight-card" v-loading="loading">
    <SearchForm
      :columns="searchColumns"
      :search-param="searchParam"
      :search-col="{ xs: 1, sm: 2, md: 2, lg: 4, xl: 4 }"
      :search="resetAndLoad"
      :reset="resetSearch"
    >
      <template #cluster="{ searchParam: params }">
        <ClusterScopeSelect v-model="params.cluster" :scope="scope" />
      </template>
    </SearchForm>

    <el-alert
      v-if="coverage && !coverage.complete"
      class="coverage-alert"
      type="warning"
      :closable="false"
      show-icon
      :title="coverageMessage"
    />

    <ProTable
      v-if="activeTab === 'traffic'"
      row-key="id"
      :data="trafficRows"
      :pagination="false"
      :tool-button="false"
      :columns="trafficColumns"
    />
    <ProTable
      v-else-if="activeTab === 'vulnerabilities'"
      row-key="id"
      :data="vulnerabilityRows"
      :pagination="false"
      :tool-button="false"
      :columns="vulnerabilityColumns"
    />
    <ProTable v-else row-key="id" :data="driftRows" :pagination="false" :tool-button="false" :columns="driftColumns" />

    <div class="pagination">
      <el-pagination
        v-model:current-page="pageNum"
        v-model:page-size="pageSize"
        :total="total"
        :page-sizes="[20, 50, 100]"
        layout="total, sizes, prev, pager, next"
        @current-change="load"
        @size-change="resetAndLoad"
      />
    </div>
  </el-card>
</template>

<script setup lang="ts">
import { computed, h, onMounted, reactive, ref, watch } from "vue";
import { ElTag } from "element-plus";
import { t } from "@liujitcn/kratos-admin-core";
import { useRoute } from "vue-router";
import SearchForm from "@liujitcn/kratos-admin-core/components/SearchForm/index.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import ClusterScopeSelect from "../../components/clusters/ClusterScopeSelect.vue";
import { useClusterScope } from "../../components/clusters/cluster-scope";
import { clusterInsightService } from "../../api/manager/admin/v1/cluster_insight";
import type {
  DeliveryDrift,
  InsightCoverage,
  TrafficEdgeSnapshot,
  Vulnerability
} from "../../rpc/manager/admin/v1/cluster_insight";

defineOptions({ name: "集群洞察" });

type InsightTab = "traffic" | "vulnerabilities" | "drift";

/** 创建默认的最近一小时查询时间范围。 */
function defaultTimeRange(): [Date, Date] {
  const now = new Date();
  return [new Date(now.getTime() - 60 * 60 * 1000), now];
}

const route = useRoute();
const scope = useClusterScope();
const activeTab = computed<InsightTab>(() => {
  if (route.path.endsWith("/vulnerabilities")) return "vulnerabilities";
  if (route.path.endsWith("/drift")) return "drift";
  return "traffic";
});
const searchParam = reactive({
  cluster: "",
  namespace: "",
  timeRange: defaultTimeRange()
});
const pageNum = ref(1);
const pageSize = ref(20);
const total = ref(0);
const loading = ref(false);
const coverage = ref<InsightCoverage>();
const trafficRows = ref<TrafficEdgeSnapshot[]>([]);
const vulnerabilityRows = ref<Vulnerability[]>([]);
const driftRows = ref<DeliveryDrift[]>([]);
let generation = 0;

const searchColumns = computed(() => [
  { prop: "cluster", label: scope.scopeLabel.value },
  { prop: "namespace", label: t("manager.kube.field.namespace"), search: { el: "input" as const } },
  {
    prop: "timeRange",
    label: t("manager.kube.insight.time_window"),
    search: {
      el: "date-picker" as const,
      props: {
        type: "datetimerange",
        rangeSeparator: "-",
        startPlaceholder: t("manager.kube.insight.from"),
        endPlaceholder: t("manager.kube.insight.to")
      }
    }
  }
]);

const trafficColumns: ColumnProps[] = [
  { label: t("manager.kube.insight.edge"), minWidth: 270, render: ({ row }) => edgeCell(row as TrafficEdgeSnapshot) },
  { prop: "request_count", label: t("manager.kube.insight.request_count"), width: 120 },
  {
    label: t("manager.kube.insight.error_rate"),
    width: 120,
    render: ({ row }) => percent((row as TrafficEdgeSnapshot).error_rate)
  },
  {
    label: t("manager.kube.insight.latency"),
    minWidth: 220,
    render: ({ row }) =>
      `P50 ${number((row as TrafficEdgeSnapshot).latency_p50_ms)} / P95 ${number((row as TrafficEdgeSnapshot).latency_p95_ms)} / P99 ${number((row as TrafficEdgeSnapshot).latency_p99_ms)}`
  },
  { label: t("manager.kube.field.status"), width: 120, render: ({ row }) => statusCell((row as TrafficEdgeSnapshot).status) },
  { prop: "observed_at", label: t("manager.kube.field.observed_at"), minWidth: 180 }
];

const vulnerabilityColumns: ColumnProps[] = [
  {
    label: t("manager.kube.insight.resource"),
    minWidth: 190,
    render: ({ row }) => resourceCell((row as Vulnerability).kind, (row as Vulnerability).name, (row as Vulnerability).namespace)
  },
  { prop: "image", label: t("manager.kube.insight.image"), minWidth: 220, showOverflowTooltip: true },
  { prop: "vulnerability_id", label: t("manager.kube.insight.vulnerability_id"), width: 160 },
  {
    label: t("manager.kube.field.severity"),
    width: 110,
    render: ({ row }) =>
      h(ElTag, { type: severityType((row as Vulnerability).severity) }, () => (row as Vulnerability).severity || "—")
  },
  { label: t("manager.kube.insight.package"), minWidth: 180, render: ({ row }) => packageCell(row as Vulnerability) },
  { prop: "scanned_at", label: t("manager.kube.insight.scanned_at"), minWidth: 180 },
  { label: t("manager.kube.field.status"), width: 110, render: ({ row }) => statusCell((row as Vulnerability).freshness) }
];

const driftColumns: ColumnProps[] = [
  {
    label: t("manager.kube.insight.resource"),
    minWidth: 190,
    render: ({ row }) => resourceCell((row as DeliveryDrift).kind, (row as DeliveryDrift).name, (row as DeliveryDrift).namespace)
  },
  { prop: "source_type", label: t("manager.kube.insight.source_type"), width: 170 },
  {
    label: t("manager.kube.insight.version_compare"),
    minWidth: 240,
    render: ({ row }) => `${(row as DeliveryDrift).expected_version || "—"} → ${(row as DeliveryDrift).observed_version || "—"}`
  },
  { label: t("manager.kube.field.status"), width: 120, render: ({ row }) => statusCell((row as DeliveryDrift).drift_status) },
  { prop: "first_detected_at", label: t("manager.kube.insight.first_detected_at"), minWidth: 180 },
  { prop: "last_observed_at", label: t("manager.kube.insight.last_observed_at"), minWidth: 180 }
];

const coverageMessage = computed(() => {
  if (!coverage.value) return "";
  const reason = coverage.value.limited_by ? ` (${coverage.value.limited_by})` : "";
  if (coverage.value.rbac_withheld) return `${t("manager.kube.insight.rbac_withheld")}${reason}`;
  if (coverage.value.stale) return `${t("manager.kube.insight.stale")}${reason}`;
  if (coverage.value.truncated) return `${t("manager.kube.insight.truncated")}${reason}`;
  return `${t("manager.kube.insight.incomplete")}${reason}`;
});

function requestTimes() {
  return { from_time: searchParam.timeRange?.[0]?.toISOString() ?? "", to_time: searchParam.timeRange?.[1]?.toISOString() ?? "" };
}

async function load() {
  const current = ++generation;
  if (!searchParam.cluster) {
    total.value = 0;
    coverage.value = undefined;
    trafficRows.value = [];
    vulnerabilityRows.value = [];
    driftRows.value = [];
    return;
  }
  loading.value = true;
  try {
    const base = {
      cluster_id: searchParam.cluster,
      namespace: searchParam.namespace,
      page_num: pageNum.value,
      page_size: pageSize.value
    };
    if (activeTab.value === "traffic") {
      const result = await clusterInsightService.PageTrafficEdge({ ...base, resource_uid: "", source: "", ...requestTimes() });
      if (current !== generation) return;
      trafficRows.value = result.items ?? [];
      total.value = result.total ?? 0;
      coverage.value = result.coverage;
    } else if (activeTab.value === "vulnerabilities") {
      const result = await clusterInsightService.PageVulnerability({
        ...base,
        resource_uid: "",
        image: "",
        severity: "",
        freshness: ""
      });
      if (current !== generation) return;
      vulnerabilityRows.value = result.items ?? [];
      total.value = result.total ?? 0;
      coverage.value = result.coverage;
    } else {
      const result = await clusterInsightService.PageDeliveryDrift({
        ...base,
        resource_uid: "",
        source_type: "",
        drift_status: "",
        ...requestTimes()
      });
      if (current !== generation) return;
      driftRows.value = result.items ?? [];
      total.value = result.total ?? 0;
      coverage.value = result.coverage;
    }
  } finally {
    if (current === generation) loading.value = false;
  }
}

function resetAndLoad() {
  pageNum.value = 1;
  return load();
}

/** 重置集群洞察筛选条件并重新加载默认时间范围。 */
function resetSearch() {
  searchParam.cluster = scope.clusters.value[0]?.id ?? "";
  searchParam.namespace = "";
  searchParam.timeRange = defaultTimeRange();
  pageNum.value = 1;
  return load();
}

/** 在 集群洞察 菜单切换后重新加载对应的洞察数据。 */
function reloadForRoute() {
  pageNum.value = 1;
  return load();
}

function endpoint(name: string, namespaceValue: string, kind: string) {
  return `${kind || "Resource"} ${name || "—"}${namespaceValue ? ` / ${namespaceValue}` : ""}`;
}

function edgeCell(row: TrafficEdgeSnapshot) {
  return h("div", [
    h(
      "div",
      `${endpoint(row.from_name, row.from_namespace, row.from_kind)} → ${endpoint(row.to_name, row.to_namespace, row.to_kind)}`
    ),
    h("small", row.source || "—")
  ]);
}

function resourceCell(primary: string, secondary: string, tertiary: string, separator = " / ") {
  return h("div", [h("div", `${primary || "—"}${secondary ? `${separator}${secondary}` : ""}`), h("small", tertiary || "—")]);
}

function packageCell(row: Vulnerability) {
  return h("div", [
    h("div", row.package_name || "—"),
    h("small", `${row.installed_version || "—"} → ${row.fixed_version || "—"}`)
  ]);
}

function statusCell(value: string) {
  return h(ElTag, { type: statusType(value) }, () => statusLabel(value));
}

function number(value: number) {
  return Number.isFinite(value) && value > 0 ? `${value.toFixed(1)} ms` : "—";
}

function percent(value: number) {
  return Number.isFinite(value) && value > 0 ? `${(value * 100).toFixed(2)}%` : "0%";
}

function statusLabel(value: string) {
  const key = `manager.kube.insight.status.${value || "unknown"}`;
  const label = t(key);
  return label === key ? value || "unknown" : label;
}

function statusType(value: string): "success" | "warning" | "danger" | "info" {
  if (["fresh", "synced"].includes(value)) return "success";
  if (["partial", "stale", "drifted"].includes(value)) return "warning";
  if (["open", "critical"].includes(value)) return "danger";
  return "info";
}

function severityType(value: string): "success" | "warning" | "danger" | "info" {
  if (["CRITICAL", "HIGH", "critical", "high"].includes(value)) return "danger";
  if (["MEDIUM", "medium"].includes(value)) return "warning";
  if (["LOW", "low"].includes(value)) return "info";
  return "success";
}

onMounted(async () => {
  await scope.load();
  searchParam.cluster = scope.clusters.value[0]?.id ?? "";
  await load();
});

watch(() => route.path, reloadForRoute);
</script>

<style scoped>
.insight-card {
  min-height: 560px;
}
.coverage-alert {
  margin-bottom: 12px;
}
.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
:deep(.el-table small),
small {
  display: block;
  color: var(--el-text-color-secondary);
  margin-top: 3px;
}
</style>
