import { defineAsyncComponent } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { enumOptions } from "../shared/enums";
import { deliveryFields } from "../applications/delivery";
import { resourceInfoService } from "../../api/manager/admin/v1/resource_info";
import type { TableConfig, Row } from "../shared/types";

export const resourceInfoTable: TableConfig = {
  title: "resource_info",
  detailComponent: defineAsyncComponent(() => import("./ResourceDetail.vue")),
  fields: ["name", "kind", "cluster_id", "namespace", "resource_summary", "health_status", "health_reason", "observed_at"],
  search: ["keyword", "cluster_id", "namespace", "kind", "health_status"],
  get searchConfig() {
    return { health_status: { el: 'select' as const, key: 'health_statuses', enum: enumOptions('resource_info', 'health_status')?.filter(option => option.value > 0), props: { multiple: true } } };
  },
  page: async request => {
    const response = await resourceInfoService.PageResourceInfo(request);
    const items = (response.resource_infos ?? []).map(row => ({ ...row, resource_summary: resourceSummaryText(row.summary), ...(request.delivery_view ? deliveryFields(row) : {}) })) as unknown as Row[];
    return { items, total: Number(response.total ?? 0) };
  },
  get: async id => await resourceInfoService.GetResourceInfo({ id }) as unknown as Row,
};

export const deliveryInfoTable: TableConfig = {
  ...resourceInfoTable,
  fields: ['name', 'cluster_id', 'namespace', 'delivery_source', 'delivery_version', 'health_status', 'delivery_sync_status', 'delivery_revision'],
  search: ['keyword', 'cluster_id', 'namespace'],
};

function resourceSummaryText(raw: string): string {
  let fields: Record<string, unknown>;
  try { fields = JSON.parse(raw || '{}') ?? {}; } catch { return '—'; }
  const parts: string[] = [];
  if (fields.phase) parts.push(String(fields.phase));
  if (fields.service_type) parts.push(String(fields.service_type));
  if (Array.isArray(fields.hosts)) parts.push(fields.hosts.join(', '));
  if (fields.endpoint_count !== undefined) parts.push(`${fields.ready_endpoints ?? '—'}/${fields.endpoint_count} Ready`);
  if (fields.ready_replicas !== undefined || fields.desired_replicas !== undefined) parts.push(`${fields.ready_replicas ?? '—'}/${fields.desired_replicas ?? '—'}`);
  if (typeof fields.capacity_bytes === 'number') parts.push(`${Number((fields.capacity_bytes / 2 ** 30).toFixed(2))} GiB`);
  if (fields.storage_class) parts.push(String(fields.storage_class));
  if (fields.key_count !== undefined) parts.push(`${t('manager.kube.field.key_count')}: ${fields.key_count}`);
  if (fields.job_succeeded !== undefined) parts.push(`${fields.job_succeeded}/${fields.job_completions ?? '—'}`);
  if (fields.cron_schedule) parts.push(String(fields.cron_schedule));
  if (fields.hpa_min_replicas !== undefined) parts.push(`${fields.hpa_min_replicas}–${fields.hpa_max_replicas ?? '—'}`);
  if (fields.revision) parts.push(String(fields.revision));
  if (fields.restart_count !== undefined) parts.push(`${t('manager.kube.field.restart_count')}: ${fields.restart_count}`);
  return parts.filter(Boolean).join(' · ') || '—';
}
