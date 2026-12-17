import dayjs from 'dayjs';

/** dayjs 全局 locale（由 core 在切换语言时同步）到 BCP 47 的映射。 */
const DAYJS_TO_BCP47: Record<string, string> = {
  'zh-cn': 'zh-CN', 'zh-tw': 'zh-TW', 'ja': 'ja-JP', 'en': 'en-US',
};
const TIME_FORMAT: Intl.DateTimeFormatOptions = {
  year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
};

/** 将接口时间按当前界面语言显示为本地时间，保留无法解析的原值。 */
export function displayTime(value: unknown): string {
  if (typeof value !== 'string' || value === '') return '—';
  const time = dayjs(value);
  if (!time.isValid()) return value;
  try {
    const name = String(dayjs.locale() || '').toLowerCase();
    const locale = DAYJS_TO_BCP47[name] ?? 'zh-CN';
    return new Intl.DateTimeFormat(locale, TIME_FORMAT).format(time.toDate());
  } catch {
    return time.format('YYYY-MM-DD HH:mm:ss');
  }
}

/** 关系字段只用于关联和提交，详情、操作结果和嵌套摘要共用同一过滤规则。 */
export function isIdentifier(key: string) {
  return /(?:^|_)(?:u?ids?|by)$/i.test(key) || /(?:Uid|Id|ID)s?$|(?:created|updated|acknowledged)By$/.test(key)
    || ['operation_key', 'request_hash', 'fingerprint', 'active_key'].includes(key);
}

/** 关联名称按原字段顺序展示，范围信息由统一的租户和集群列展示。 */
export function displayFields(row: Record<string, unknown>) {
  const fields = new Map<string, unknown>();
  for (const key of Object.keys(row)) {
    const field = key.endsWith('_by') ? `${key}_name` : key.replace(/_id$/, '_name');
    if (isIdentifier(field) || ['tenant_name', 'project_name', 'cluster_name'].includes(field)) continue;
    if (field.endsWith('_name') && !row[field]) continue;
    fields.set(field, row[field]);
  }
  return Object.fromEntries(fields);
}

/** 过滤结构化摘要中的关联键，保持编辑模型、原始清单和日志不变。 */
export function displayValue(value: unknown, field?: string): string {
  if (field?.endsWith('_at')) return displayTime(value);
  if (value == null || value === '') return '—';
  if (typeof value === 'string' && /^\s*[[{]/.test(value)) {
    const raw = value;
    try { value = JSON.parse(raw); } catch { return raw; }
  }
  return typeof value === 'object'
    ? JSON.stringify(value, (key, item) => isIdentifier(key) ? undefined : item, 2)
    : String(value);
}

/** 目录按租户和项目联合匹配，不能用凭据、事件等记录自身的主键查集群。 */
export function scopeName(
  row: { id?: unknown; tenant_id?: unknown; project_id?: unknown; cluster_id?: unknown; tenant_name?: unknown; project_name?: unknown; cluster_name?: unknown },
  isDefaultTenant: boolean,
  projects: ReadonlyMap<string, { tenantName: string; projectName: string }>,
  clusters: ReadonlyMap<string, { tenant_id: string; project_id: string; name: string }>,
) {
  const cluster = clusters.get(String(row.cluster_id || ''));
  const tenantId = row.tenant_id || cluster?.tenant_id;
  const projectId = row.project_id || cluster?.project_id;
  const info = projects.get(`${isDefaultTenant ? tenantId : '0'}:${projectId}`);
  const tenant = isDefaultTenant && (row.tenant_name || info?.tenantName);
  const name = row.cluster_name || cluster?.name || row.project_name || info?.projectName;
  return [tenant, name].filter(Boolean).join(' / ');
}
