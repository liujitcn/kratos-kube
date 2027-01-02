import { t } from '@liujitcn/kratos-admin-core';
import { enumOptionKeys } from './enum-option-keys';

export { enumOptionKeys };

/** 返回固定枚举的当前语言选项，供表格筛选复用。 */
export function enumOptions(table:string, field:string) {
  return enumOptionKeys(table, field)?.map(option => ({ ...option, label: t(option.label) }));
}

const actionKeys = new Map([
  ['create', 'manager.kube.application.resource_create'],
  ['apply', 'manager.kube.application.resource_apply'],
  ['delete', 'manager.kube.application.resource_delete'],
  ['skip', 'manager.kube.application.resource_skip'],
  ['restart', 'manager.kube.operation_restart'],
  ['scale', 'manager.kube.operation_scale'],
  ['deploy', 'manager.kube.application.deploy'],
  ['upgrade', 'manager.kube.application.upgrade'],
  ['auto_upgrade', 'manager.kube.application.auto_upgrade'],
  ['auto_rollback', 'manager.kube.application.auto_rollback'],
  ['auto_config', 'manager.kube.application.auto_config'],
  ['auto_check', 'manager.kube.application.auto_check'],
  ['auto_approve', 'manager.kube.application.auto_approve'],
  ['rollback', 'manager.kube.application.rollback'],
  ['uninstall', 'manager.kube.application.uninstall'],
]);
const releaseStatusKeys = new Map([
  ['pending', 'manager.kube.enum.operation.1'],
  ['ready', 'manager.kube.application.preview_ready'],
  ['failed', 'manager.kube.enum.operation.4'],
  ['succeeded', 'manager.kube.enum.operation.3'],
]);

/** 翻译操作记录及发布明细的字符串编码，保留未知编码供排查。 */
export function enumLabel(table:string, field:string, value:unknown) {
  if (value === null || value === undefined || value === '') return undefined;
  if ((table === 'operation_record' && field === 'action') || table === 'release_item') {
    const key = (field === 'action' ? actionKeys : releaseStatusKeys).get(String(value));
    return key ? t(key) : String(value);
  }
  return enumOptions(table,field)?.find(option => option.value === Number(value))?.label;
}

const coverageReasonKeys = new Map([
  ['permission_denied', 'manager.kube.enum.collection.4'],
  ['no_data', 'manager.kube.insight.status.no_data'],
  ['collector_not_initialized', 'manager.kube.coverage.collector_not_initialized'],
  ['interrupted', 'manager.kube.coverage.interrupted'],
  ['resync_required', 'manager.kube.coverage.resync_required'],
  ['resource_projection_missing', 'manager.kube.coverage.resource_projection_missing'],
  ['page_size', 'manager.kube.coverage.page_size'],
  ['source_coverage', 'manager.kube.coverage.source_coverage'],
  ['stale_source', 'manager.kube.coverage.stale_source'],
  ['insight_store_unavailable', 'manager.kube.coverage.insight_store_unavailable'],
  ['max_items', 'manager.kube.coverage.max_items'],
  ['max_bytes', 'manager.kube.coverage.max_bytes'],
  ['source_limit', 'manager.kube.coverage.source_limit'],
]);

/** 按当前语言显示拓扑、洞察及异常证据的覆盖限制，未知编码由页面使用通用提示。 */
export function coverageReason(code?: string) {
  const key = coverageReasonKeys.get(code ?? '');
  return key ? t(key) : '';
}
