<template>
  <div class="issue-detail">
    <el-descriptions :column="2" border>
      <el-descriptions-item :label="t('manager.kube.field.issue_id')">{{ issue.id }}</el-descriptions-item>
      <el-descriptions-item :label="t('manager.kube.field.issue_category')">{{ categoryLabel(issue.category) }}</el-descriptions-item>
      <el-descriptions-item :label="t('manager.kube.field.issue_code')">{{ issue.code || '—' }}</el-descriptions-item>
      <el-descriptions-item :label="t('manager.kube.field.severity')">{{ severityLabel(issue.severity) }}</el-descriptions-item>
      <el-descriptions-item :label="t('manager.kube.field.cluster_id')">{{ issue.cluster_id || '—' }}</el-descriptions-item>
      <el-descriptions-item :label="t('manager.kube.field.resource')">{{ resourceLabel(issue) }}</el-descriptions-item>
      <el-descriptions-item :label="t('manager.kube.field.last_observed_at')">{{ issue.last_observed_at || '—' }}</el-descriptions-item>
      <el-descriptions-item :label="t('manager.kube.field.fingerprint')">{{ issue.fingerprint || '—' }}</el-descriptions-item>
      <el-descriptions-item :label="t('manager.kube.field.issue_handling_status')">{{ handlingLabel(issue.handling_status) }}</el-descriptions-item>
      <el-descriptions-item :label="t('manager.kube.field.latest_summary')" :span="2">{{ issue.latest_summary || '—' }}</el-descriptions-item>
    </el-descriptions>
    <el-alert v-if="context?.coverage?.truncated" class="coverage" type="warning" :closable="false" :title="t('manager.kube.issue_context_truncated', { reason: context.coverage.limited_by })" />
    <div v-if="canExport || canHandle" class="actions">
      <template v-if="canExport">
        <el-button size="small" :icon="Download" :loading="exporting" @click="exportContext('markdown')">{{ t('manager.kube.issue_export_markdown') }}</el-button>
        <el-button size="small" :icon="Download" :loading="exporting" @click="exportContext('json')">{{ t('manager.kube.issue_export_json') }}</el-button>
      </template>
      <template v-if="canHandle">
        <el-button v-if="Number(issue.handling_status) !== IssueHandlingStatus.ISSUE_HANDLING_STATUS_ACKNOWLEDGED" size="small" :icon="CircleCheck" @click="updateHandling(IssueHandlingStatus.ISSUE_HANDLING_STATUS_ACKNOWLEDGED)">{{ t('manager.kube.issue_acknowledge') }}</el-button>
        <el-button v-if="Number(issue.handling_status) !== IssueHandlingStatus.ISSUE_HANDLING_STATUS_SUPPRESSED" size="small" :icon="CircleClose" type="warning" @click="updateHandling(IssueHandlingStatus.ISSUE_HANDLING_STATUS_SUPPRESSED)">{{ t('manager.kube.issue_suppress') }}</el-button>
        <el-button v-if="Number(issue.handling_status) !== IssueHandlingStatus.ISSUE_HANDLING_STATUS_OPEN" size="small" :icon="Refresh" type="info" @click="updateHandling(IssueHandlingStatus.ISSUE_HANDLING_STATUS_OPEN)">{{ t('manager.kube.issue_reopen') }}</el-button>
      </template>
    </div>
    <el-divider content-position="left">{{ t('manager.kube.issue_evidence') }}</el-divider>
    <el-empty v-if="!loading && !context?.evidence?.length" :description="t('manager.kube.no_issue_evidence')" />
    <el-timeline v-else>
      <el-timeline-item v-for="item in context?.evidence ?? []" :key="`${item.type}:${item.source_ref}`" :timestamp="item.observed_at" placement="top">
        <el-card shadow="never" class="admin-page-card">
          <div class="evidence-title">{{ item.type }} · {{ item.source }}</div>
          <div class="evidence-summary">{{ item.summary || '—' }}</div>
          <div class="evidence-meta">{{ item.source_ref }}<span v-if="item.resource_version"> · rv={{ item.resource_version }}</span></div>
        </el-card>
      </el-timeline-item>
    </el-timeline>
    <el-skeleton v-if="loading" :rows="5" animated />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import { ElMessage, ElMessageBox } from "element-plus";
import { CircleCheck, CircleClose, Download, Refresh } from "@element-plus/icons-vue";
import { issueService } from "../../api/manager/admin/v1/issue";
import { IssueHandlingStatus } from "../../rpc/manager/admin/v1/issue";
import type { IssueContext } from "../../rpc/manager/admin/v1/issue";
import type { Row } from "../shared/types";

const props = defineProps<{ row: Row }>();
const { BUTTONS } = useAuthButtons();
const issue = ref<Row>({ ...props.row });
const canExport = computed(() => BUTTONS.value["kube:issue:export"]);
// 后端只允许处置已持久化的异常项，告警、资源和评估投影只能查看或导出。
const canHandle = computed(() => BUTTONS.value["kube:issue:handle"] && issue.value.id.startsWith("issue:"));
const context = ref<IssueContext>();
const loading = ref(false);
const exporting = ref(false);

function categoryLabel(value: unknown) {
  return ({ 1: t("manager.kube.issue_category.resource_health"), 2: t("manager.kube.issue_category.alert"), 3: t("manager.kube.issue_category.assessment") } as Record<number, string>)[Number(value)] ?? "—";
}

function severityLabel(value: unknown) {
  return ({ 1: t("manager.kube.severity.info"), 2: t("manager.kube.severity.warning"), 3: t("manager.kube.severity.critical") } as Record<number, string>)[Number(value)] ?? "—";
}

function handlingLabel(value: unknown) {
  return ({
    [IssueHandlingStatus.ISSUE_HANDLING_STATUS_OPEN]: t("manager.kube.issue_handling.open"),
    [IssueHandlingStatus.ISSUE_HANDLING_STATUS_ACKNOWLEDGED]: t("manager.kube.issue_handling.acknowledged"),
    [IssueHandlingStatus.ISSUE_HANDLING_STATUS_SUPPRESSED]: t("manager.kube.issue_handling.suppressed"),
  } as Record<number, string>)[Number(value)] ?? "—";
}

function resourceLabel(row: Row) {
  return [row.namespace, `${row.kind ?? ""}/${row.name ?? ""}`].filter(Boolean).join("/") || "—";
}

async function exportContext(format: "json" | "markdown") {
  exporting.value = true;
  try {
    const result = await issueService.ExportIssueContext({ id: String(issue.value.id), format, max_items: 50, max_bytes: 262144, time_window_seconds: 86400, resource_kinds: [] });
    const blob = new Blob([result.content], { type: format === "json" ? "application/json;charset=utf-8" : "text/markdown;charset=utf-8" });
    const link = document.createElement("a");
    link.href = URL.createObjectURL(blob);
    link.download = result.filename || `issue-${props.row.id}.${format === "json" ? "json" : "md"}`;
    link.click();
    URL.revokeObjectURL(link.href);
  } finally {
    exporting.value = false;
  }
}

async function updateHandling(status: IssueHandlingStatus) {
  let reason = "";
  if (status === IssueHandlingStatus.ISSUE_HANDLING_STATUS_SUPPRESSED) {
    const result = await ElMessageBox.prompt(t("manager.kube.issue_reason_prompt"), t("manager.kube.issue_suppress"), {
      inputType: "textarea",
      inputPlaceholder: t("manager.kube.issue_reason_placeholder"),
      inputValidator: value => value ? true : t("manager.kube.issue_reason_required"),
      confirmButtonText: t("common.action.confirm"),
      cancelButtonText: t("common.action.cancel"),
    });
    reason = result.value;
  } else {
    await ElMessageBox.confirm(t("manager.kube.issue_handling_confirm"), t("common.action.confirm"), { type: "warning" });
  }
  const result = await issueService.UpdateIssueHandling({ id: String(issue.value.id), status, reason });
  issue.value = { ...issue.value, ...result };
  ElMessage.success(t("common.message.success"));
}

onMounted(async () => {
  loading.value = true;
  try {
    context.value = await issueService.GetIssueContext({ id: String(issue.value.id), max_items: 50, max_bytes: 262144, time_window_seconds: 86400, resource_kinds: [] });
  } finally {
    loading.value = false;
  }
});
</script>

<style scoped>
.issue-detail { display: flex; flex-direction: column; gap: 16px; }
.coverage { margin-top: 4px; }
.actions { display: flex; gap: 8px; }
.evidence-title { font-weight: 600; }
.evidence-summary { margin-top: 6px; white-space: pre-wrap; word-break: break-word; }
.evidence-meta { margin-top: 8px; color: var(--el-text-color-secondary); font-size: 12px; }
</style>
