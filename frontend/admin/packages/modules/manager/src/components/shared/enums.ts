import { t } from '@liujitcn/kratos-admin-core';

const groupByField: Record<string, string> = {
  namespace_scope:'namespace_scope', credential_type:'credential', auth_type:'auth', connection_status:'connection', health_status:'health', source_type:'source', cluster_scope_type:'source_scope', scope_type:'resource_scope', event_type:'event', change_type:'change', change_category:'change_category', signal_type:'signal', severity:'severity', action_type:'alert_action', target_type:'target', assessment_type:'assessment_type', result:'assessment_result', category:'resource_category',
};
const statusByTable: Record<string,string> = {resource_collection:'collection',alert_record:'alert',operation_record:'operation',assessment_task:'assessment'};
const values: Record<string,number> = {namespace_scope:3,credential:2,auth:2,connection:5,health:7,source:2,source_scope:2,resource_scope:3,event:3,change:4,change_category:6,signal:4,severity:3,alert_action:3,target:5,assessment_type:2,assessment_result:5,resource_category:8,collection:6,alert:4,operation:6,assessment:5,enabled:2};

function enumGroup(table: string, field: string) {
  const group = field === 'status' ? (statusByTable[table] ?? 'enabled') : field === 'category' && table !== 'resource_info' ? undefined : groupByField[field];
  return group && values[group] !== undefined ? group : undefined;
}

/** 返回固定枚举的国际化键选项，供表单配置复用。 */
export function enumOptionKeys(table: string, field: string) {
  const group = enumGroup(table, field);
  if (!group) return undefined;
  return Array.from({ length: values[group] + 1 }, (_, value) => ({ value, label: `manager.kube.enum.${group}.${value}` }));
}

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
