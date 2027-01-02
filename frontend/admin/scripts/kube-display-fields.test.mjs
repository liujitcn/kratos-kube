import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { displayFields, displayValue, isIdentifier, scopeName } from '../packages/modules/manager/src/components/shared/display-fields.ts';
import { enumOptionKeys } from '../packages/modules/manager/src/components/shared/enum-option-keys.ts';
import { alertRuleForm, clusterCredentialForm, clusterDataSourceForm, clusterInfoForm, notificationSelection } from '../packages/modules/manager/src/components/shared/forms.ts';

const projects = new Map([
  ['1:3', { tenantName: '示例租户', projectName: '生产集群' }],
  ['0:3', { tenantName: '', projectName: '本租户集群' }]
]);
const clusters = new Map([['2', { tenant_id: '1', project_id: '3', name: '其他集群' }]]);

test('异常项分类使用独立的四语标签，不与资源分类混用', () => {
  const options = enumOptionKeys('issue', 'category');
  assert.deepEqual(options, [
    { value: 1, label: 'manager.kube.issue_category.resource_health' },
    { value: 2, label: 'manager.kube.issue_category.alert' },
    { value: 3, label: 'manager.kube.issue_category.assessment' },
  ]);
  assert.equal(enumOptionKeys('resource_info', 'category')[1].label, 'manager.kube.enum.resource_category.1');
  for (const locale of ['zh-CN', 'zh-TW', 'en-US', 'ja-JP']) {
    const messages = JSON.parse(readFileSync(new URL(`../packages/modules/manager/src/locales/${locale}.json`, import.meta.url), 'utf8'));
    for (const { label } of options) assert.ok(messages[label], `${locale} 缺少 ${label}`);
  }
});

test('凭据详情只显示授权范围与人员名称，不将凭据主键误作集群主键', () => {
  const row = Object.freeze({ id: '2', tenant_id: '1', project_id: '3', name: 'kubeconfig', created_by: '1', updated_by: '1', status: 1 });
  assert.equal(scopeName(row, true, projects, clusters), '示例租户 / 生产集群');
  assert.equal(scopeName(row, false, projects, clusters), '本租户集群');
  assert.equal(scopeName(row, true, new Map(), clusters), '');
  assert.deepEqual(displayFields(row), { name: 'kubeconfig', status: 1 });
  const named = displayFields({ ...row, created_by_name: '张三', updated_by_name: '李四' });
  assert.deepEqual(Object.keys(named), ['name', 'created_by_name', 'updated_by_name', 'status']);
  assert.equal(named.created_by_name, '张三');
  assert.equal(named.updated_by_name, '李四');
});

test('跨集群行按集群匹配，目录缺失时采用返回的名称，不能回显租户、项目或集群编号', () => {
  assert.equal(scopeName({ cluster_id: '2' }, true, projects, clusters), '示例租户 / 其他集群');
  assert.equal(scopeName({ cluster_id: '4', cluster_name: '已下线' }, true, projects, clusters), '已下线');
  assert.equal(scopeName({ tenant_id: '5', project_id: '3' }, true, projects, clusters), '');
  assert.equal(scopeName({ cluster_id: '4' }, true, projects, clusters), '');
});

test('告警、审计及操作结果的无名关联字段隐藏，保留业务名称、零值和布尔值', () => {
  const raw = { id: '9', user_id: '11', acknowledged_by: '11', rule_id: '13', rule_name: '内存告警', user_name: '',
    acknowledged_by_name: '张三', operation_key: 'uuid', request_id: 'request', trace_id: 'trace', operation_log_id: 'log',
    cluster_uid: 'uid', uid: 'uid', active_key: 1, fingerprint: 'hash', request_hash: 'hash', retry_count: 0, enabled: false };
  assert.deepEqual(displayFields(raw), { rule_name: '内存告警', acknowledged_by_name: '张三', retry_count: 0, enabled: false });
  assert.equal(displayValue(0), '0');
  assert.equal(displayValue(false), 'false');
  assert.equal(displayValue('plain text'), 'plain text');
});

test('嵌套 JSON 不展示 ID 或 UID，保留同级名称、数值及原始数据', () => {
  const raw = { event_ids: ['44'], ancestor_uids: ['33'], nested: [{ ownerUid: '22', resourceID: 11, name: 'api', ready: true }], valid: false };
  const expected = { nested: [{ name: 'api', ready: true }], valid: false };
  assert.deepEqual(JSON.parse(displayValue(raw)), expected);
  assert.deepEqual(JSON.parse(displayValue(JSON.stringify(raw))), expected);
  assert.equal(raw.nested[0].resourceID, 11);
  for (const field of ['cluster_uid', 'rule_id', 'eventUID', 'resourceId', 'ownerUid', 'related_uids', 'created_by']) {
    assert.equal(isIdentifier(field), true, field);
  }
  for (const field of ['valid', 'status', 'identity', 'app_name', 'resource_version']) assert.equal(isIdentifier(field), false, field);
});

test('配置表单不要求用户填写内部编号，通知选择保留不可见用户及原有策略', () => {
  for (const config of [alertRuleForm, clusterInfoForm, clusterCredentialForm, clusterDataSourceForm]) {
    for (const field of config.fields.filter(item => isIdentifier(item.prop))) assert.equal(field.component, 'select', field.prop);
  }
  const config = { user_ids: [1, 2], phases: ['firing'], strategy: 'all' };
  const selection = notificationSelection(JSON.stringify(config), [1, 3]);
  assert.deepEqual(selection.users, [1]);
  assert.deepEqual(JSON.parse(selection.setUsers([3])), { ...config, user_ids: [2, 3] });
  assert.deepEqual(JSON.parse(selection.setPhases(['resolved'])), { ...config, phases: ['resolved'] });
  assert.deepEqual(notificationSelection('', []).users, []);
});

test('管理端公共模块不能将内部编号用作表格列、直接插值或确认弹窗名称', () => {
  const app = createRequire(new URL('../apps/admin/package.json', import.meta.url));
  const violations = [];
  for (const module of ['system', 'bi', 'rag']) {
    const root = dirname(app.resolve(`@liujitcn/kratos-admin-${module}`));
    for (const path of readdirSync(root, { recursive: true })) {
      if (!/^(views|components)\/.*\.vue$/.test(path)) continue;
      const code = readFileSync(join(root, path), 'utf8');
      const forbidden = /\{\{\s*(?:\w+\??\.)*(?:id|\w+_(?:id|uid|by))\s*(?:\|\| ['"][—-]['"])?\s*\}\}|`ID:\s*\$\{|<el-table-column\s+prop="(?:id|\w+_id)"|\{\s*prop: "id",\s*label: [^\n]+width:/g;
      for (const [match] of code.matchAll(forbidden)) violations.push(`${module}/${path} ${match}`);
    }
  }
  // 0.1.50 的发布包仍显示这两列，升级底座后恢复完整检查。
  const knownViolations = app('@liujitcn/kratos-admin-system/package.json').version === '0.1.50'
    ? [
        'system/views/ai/memory/index.vue <el-table-column prop="id"',
        'system/views/ai/memory/index.vue <el-table-column prop="message_id"'
      ]
    : [];
  assert.deepEqual(violations.filter(violation => !knownViolations.includes(violation)), []);
});
