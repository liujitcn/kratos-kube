import { defBaseUserService } from '@liujitcn/kratos-admin-system/api/system/admin/v1/base_user';
import { defBaseMessageCategoryService } from '@liujitcn/kratos-admin-system/api/system/admin/v1/base_message_category';
import { alertRecordService } from './alert_record';
import { assessmentTaskService } from './assessment_task';
import { clusterCredentialService } from './cluster_credential';
import type { Row } from '../../../../components/shared/types';

const actors = { created_by: 'created_by_name', updated_by: 'updated_by_name', acknowledged_by: 'acknowledged_by_name', user_id: 'user_name' };

/** 只批量查询本页需要的用户，名称不可见时保留原始操作参数。 */
export async function withUserNames(rows: Row[], fields = Object.values(actors)): Promise<Row[]> {
  const pairs = Object.entries(actors).filter(([, name]) => fields.includes(name));
  const ids = new Set<number>();
  for (const row of rows) {
    for (const [key, name] of pairs) {
      const id = Number(row[key]);
      if (!row[name] && Number.isSafeInteger(id) && id > 0) ids.add(id);
    }
  }
  if (!ids.size) return rows;
  try {
    const response = await defBaseUserService.ListBaseUser({ ids: [...ids] });
    const names = new Map(response.base_users.map(user => [String(user.id), user.nick_name || user.user_name]));
    return rows.map(row => {
      const result = { ...row };
      for (const [key, name] of pairs) {
        const label = names.get(String(row[key]));
        if (label && !row[name]) result[name] = label;
      }
      return result;
    });
  } catch {
    // 账号可以查看业务记录但不一定可以查看用户目录。
    return rows;
  }
}

/** 根据当前规则的租户加载可见接收人。 */
export async function notificationUsers(tenantId: string) {
  const tenant_id = Number(tenantId);
  if (!Number.isSafeInteger(tenant_id) || tenant_id <= 0) return [];
  const { list } = await defBaseUserService.OptionBaseUser({ tenant_id, keyword: '' });
  return (list ?? []).filter(item => item.label);
}

/** 消息分类接口返回数字，运维接口使用字符串关联。 */
export async function messageCategoryOptions() {
  const { list } = await defBaseMessageCategoryService.OptionBaseMessageCategory({});
  return (list ?? []).filter(item => item.label).map(item => ({ ...item, value: String(item.value) }));
}

/** 在用户打开单条详情时按需解析关联名称，已删除或不可见的关联不阻塞详情。 */
export async function withDetailNames(row: Row) {
  const config = row.notification_config ? JSON.parse(String(row.notification_config)) : undefined;
  const recipients: Row[] = Array.isArray(config?.user_ids) ? config.user_ids.map(id => ({ id: String(id), user_id: id })) : [];
  const [result, ...users] = await withUserNames([row, ...recipients]);
  const detail = { ...result };
  if (recipients.length) {
    const { user_ids: _ids, ...settings } = config;
    const names = users.map(user => user.user_name).filter(Boolean);
    if (names.length) detail.notification_users = names.join(', ');
    if (Object.keys(settings).length) detail.notification_config = settings;
    else delete detail.notification_config;
  }
  try {
    if (row.credential_id && !row.credential_name) {
      detail.credential_name = (await clusterCredentialService.GetClusterCredential({ id: String(row.credential_id) })).name;
    }
    if (row.message_category_id && !row.message_category_name) {
      detail.message_category_name = (await messageCategoryOptions()).find(item => item.value === row.message_category_id)?.label;
    }
    if (row.alert_id && !row.alert_name) {
      const alert = await alertRecordService.GetAlertRecord({ id: String(row.alert_id) });
      detail.alert_name = alert.title || alert.rule_name;
    }
    if (row.assessment_id && !row.assessment_name) {
      detail.assessment_name = (await assessmentTaskService.GetAssessmentTask({ id: String(row.assessment_id) })).name;
    }
  } catch {
    // 请求层已处理关联查询错误，继续展示当前记录。
  }
  return detail;
}
