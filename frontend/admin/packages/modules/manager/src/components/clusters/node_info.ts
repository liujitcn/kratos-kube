import { t } from '@liujitcn/kratos-admin-core';
import { resourceInfoTable } from '../resources/resource_info';
import type { TableConfig } from '../shared/types';

export const nodeInfoTable: TableConfig = {
  ...resourceInfoTable,
  fields: ['name', 'cluster_id', 'ready', 'schedulable', 'cpu_usage_percent', 'memory_usage_percent', 'node_pod_capacity', 'abnormal_conditions'],
  search: ['keyword', 'cluster_id', 'ready', 'schedulable'],
  get searchConfig() {
    return {
      ready: { el: 'select' as const, key: 'node_ready', enum: [{ label: 'manager.kube.node.ready', value: 'true' }, { label: 'manager.kube.node.not_ready', value: 'false' }] },
      schedulable: { el: 'select' as const, key: 'node_schedulable', enum: [{ label: t('manager.kube.scheduling.true'), value: 'true' }, { label: t('manager.kube.scheduling.false'), value: 'false' }] },
    };
  },
  filters: { category: 2 },
  page: async request => {
    const response = await resourceInfoTable.page(request);
    const items = response.items.map(row => {
      let summary: Record<string, unknown> = {};
      try { summary = JSON.parse(String(row.summary || '{}')) ?? {}; } catch { /* 历史摘要可能不存在 */ }
      const percent = (value: unknown) => typeof value === 'number' ? `${value.toFixed(1)}%` : '—';
      return {
        ...row,
        ready: typeof summary.ready === 'boolean' ? (summary.ready ? 'Ready' : 'NotReady') : '—',
        schedulable: typeof summary.schedulable === 'boolean' ? t(`manager.kube.scheduling.${summary.schedulable}`) : '—',
        cpu_usage_percent: percent(summary.cpu_usage_percent),
        memory_usage_percent: percent(summary.memory_usage_percent),
        node_pod_capacity: `${summary.pod_count ?? '—'}/${summary.pod_capacity ?? '—'}`,
        abnormal_conditions: Array.isArray(summary.abnormal_conditions) ? summary.abnormal_conditions.join(', ') : '—',
      };
    });
    return { items, total: response.total };
  },
};
