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
