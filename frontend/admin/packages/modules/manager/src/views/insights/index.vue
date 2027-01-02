<template>
  <div class="table-box insight-page">
    <ProTable
      ref="table"
      row-key="id"
      :columns="activeColumns"
      :request-api="requestApi"
      :request-auto="false"
      :init-param="{ page_size: 20 }"
      :search-col="{ xs: 1, sm: 2, md: 2, lg: 4, xl: 4 }"
      :tool-button="false"
      :data-callback="handleResponse"
    >
      <template #tableHeader>
        <el-alert
          v-if="coverage && !coverage.complete"
          class="coverage-alert"
          type="warning"
          :closable="false"
          show-icon
          :title="coverageMessage"
        />
      </template>
    </ProTable>
  </div>
</template>

<script setup lang="ts">
import { computed, h, onMounted, ref, watch } from "vue";
import { ElTag } from "element-plus";
import { t } from "@liujitcn/kratos-admin-core";
import { coverageReason } from "../../components/shared/enums";
import { useRoute } from "vue-router";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, ProTableInstance, SearchRenderScope } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import ClusterScopeSelect from "../../components/clusters/ClusterScopeSelect.vue";
import { useClusterScope } from "../../components/clusters/cluster-scope";
import { clusterInsightService } from "../../api/manager/admin/v1/cluster_insight";
import type {
  DeliveryDrift,
  InsightCoverage,
  PageDeliveryDriftResponse,
  PageTrafficEdgeResponse,
  PageVulnerabilityResponse,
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
const table = ref<ProTableInstance>();
const activeTab = computed<InsightTab>(() => {
  if (route.path.endsWith("/vulnerabilities")) return "vulnerabilities";
  if (route.path.endsWith("/drift")) return "drift";
  return "traffic";
});
const coverage = ref<InsightCoverage>();

/** 将标准搜索表单中的集群选择器绑定到 ProTable 的搜索参数。 */
function renderClusterSearch({ searchParam }: SearchRenderScope) {
  return h(ClusterScopeSelect, {
    scope,
    modelValue: String(searchParam.cluster || ""),
    "onUpdate:modelValue": (value: string | undefined) => { searchParam.cluster = value ?? ""; }
  });
}

renderClusterSearch.inheritAttrs = false;

const searchColumns = computed<ColumnProps[]>(() => [
  {
    prop: "cluster",
    label: scope.scopeLabel.value,
    isShow: false,
    isSetting: false,
    search: { key: "cluster", order: 1, render: renderClusterSearch }
  },
  {
    prop: "namespace",
    label: t("manager.kube.field.namespace"),
    isShow: false,
    isSetting: false,
    search: { el: "input", order: 2 }
  },
  {
    prop: "timeRange",
    label: t("manager.kube.insight.time_window"),
    isShow: false,
    isSetting: false,
    search: {
      el: "date-picker",
      order: 3,
      defaultValue: defaultTimeRange(),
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

const activeColumns = computed<ColumnProps[]>(() => {
  const columns = activeTab.value === "traffic" ? trafficColumns : activeTab.value === "vulnerabilities" ? vulnerabilityColumns : driftColumns;
  return [...columns, ...searchColumns.value];
});

const coverageMessage = computed(() => {
  if (!coverage.value) return "";
  const label = coverageReason(coverage.value.limited_by);
  const reason = label ? ` (${label})` : "";
  if (coverage.value.rbac_withheld) return `${t("manager.kube.insight.rbac_withheld")}${reason}`;
  if (coverage.value.stale) return `${t("manager.kube.insight.stale")}${reason}`;
  if (coverage.value.truncated) return `${t("manager.kube.insight.truncated")}${reason}`;
  return `${t("manager.kube.insight.incomplete")}${reason}`;
});

function requestTimes(value: unknown) {
  const range = Array.isArray(value) ? value : [];
  const toISOString = (item: unknown) => item instanceof Date ? item.toISOString() : typeof item === "string" ? item : "";
  return { from_time: toISOString(range[0]), to_time: toISOString(range[1]) };
}

type InsightResponse = PageTrafficEdgeResponse | PageVulnerabilityResponse | PageDeliveryDriftResponse;

/** 根据当前洞察页面调用对应分页接口，交给 ProTable 统一管理分页参数。 */
async function requestApi(params: Record<string, any>): Promise<InsightResponse> {
  const base = {
    cluster_id: String(params.cluster || ""),
    namespace: String(params.namespace || ""),
    page_num: Number(params.page_num || 1),
    page_size: Number(params.page_size || 20)
  };
  if (!base.cluster_id) return { items: [], total: 0, coverage: undefined };
  if (activeTab.value === "traffic") {
    return clusterInsightService.PageTrafficEdge({ ...base, resource_uid: "", source: "", ...requestTimes(params.timeRange) });
  }
  if (activeTab.value === "vulnerabilities") {
    return clusterInsightService.PageVulnerability({ ...base, resource_uid: "", image: "", severity: "", freshness: "" });
  }
  return clusterInsightService.PageDeliveryDrift({
    ...base,
    resource_uid: "",
    source_type: "",
    drift_status: "",
    ...requestTimes(params.timeRange)
  });
}

/** 将洞察接口的 items/total/coverage 响应转换为 ProTable 标准分页结构。 */
function handleResponse(response: InsightResponse) {
  coverage.value = response.coverage;
  return { list: response.items ?? [], total: response.total ?? 0 };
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
  await table.value?.getTableList();
});

watch(() => route.path, () => {
  coverage.value = undefined;
  table.value?.handleCurrentChange(1);
});
</script>

<style scoped>
.coverage-alert {
  margin: 0;
}
:deep(.el-table small),
small {
  display: block;
  color: var(--el-text-color-secondary);
  margin-top: 3px;
}
</style>
