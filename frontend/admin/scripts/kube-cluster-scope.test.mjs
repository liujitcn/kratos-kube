import assert from 'node:assert/strict';
import test from 'node:test';
import { clusterCredentialForm, clusterCredentialPayload, clusterInfoForm, clusterDataSourceForm } from '../packages/modules/manager/src/components/shared/forms.ts';
import { scopedClusterTable } from '../packages/modules/manager/src/components/clusters/scoped-cluster-table.ts';

const project = { tenant_id: '10', project_id: '20', name: '集群 A', code: 'a' };

test('只读资源表保留类别筛选并强制限定当前租户和集群项目', () => {
  const config = scopedClusterTable({ filters: { category: 1, project_id: 'other' } }, project);
  assert.deepEqual(config.filters, { category: 1, tenant_id: '10', project_id: '20' });
});

test('编辑表隐藏并固定当前项目归属以及集群基础信息', async () => {
  const saved = [];
  const config = scopedClusterTable({ edit: {
    defaults: { tenant_id: '', project_id: '', name: '', code: '', status: 1 },
    fields: ['tenant_id', 'project_id', 'name', 'code', 'status'].map(prop => ({ prop })),
    save: async form => saved.push(form),
  } }, project, { name: project.name, code: project.code });
  assert.deepEqual(config.edit.fields.map(field => field.prop), ['status']);
  await config.edit.save({ tenant_id: '99', project_id: '98', name: 'other', status: 2 });
  assert.deepEqual(saved[0], { tenant_id: '10', project_id: '20', name: '集群 A', code: 'a', status: 2 });
});

test('数据源表使用真实集群ID，保留自己的名称字段', async () => {
  const saved = [];
  const config = scopedClusterTable({ edit: {
    defaults: { cluster_id: '', name: '' },
    fields: [{ prop: 'cluster_id' }, { prop: 'name' }],
    save: async form => saved.push(form),
  } }, project, { cluster_id: '30' });
  assert.deepEqual(config.filters, { tenant_id: '10', project_id: '20', cluster_id: '30' });
  assert.deepEqual(config.edit.fields, [{ prop: 'name' }]);
  await config.edit.save({ cluster_id: '99', name: 'Prometheus' });
  assert.deepEqual(saved[0], { cluster_id: '30', name: 'Prometheus' });
});

test('凭据表单在加载时保留可选类型的翻译键，排除未指定值', () => {
  const field = clusterCredentialForm.fields.find(item => item.prop === 'credential_type');
  assert.deepEqual(field.options, [
    { value: 1, label: 'manager.kube.enum.credential.1' },
    { value: 2, label: 'manager.kube.enum.credential.2' },
  ]);
});

test('凭据表单仅在 Kubeconfig 类型下展示获取命令', () => {
  const config = scopedClusterTable({ edit: clusterCredentialForm }, project);
  const field = config.edit.fields.find(field => field.prop === 'kubeconfig_command');
  assert.ok(field);
  assert.equal(field.visible(config.edit.defaults), true);
  assert.equal(field.visible({ ...config.edit.defaults, credential_type: 2 }), false);
  assert.equal('kubeconfig_command' in config.edit.defaults, false);
});

test('Kubeconfig 使用 YAML 编辑器，监控认证按方式显示对应的输入框', () => {
  const { fields, defaults } = clusterCredentialForm;
  const visible = form => fields.filter(field => field.visible?.(form)).map(field => field.prop);
  assert.equal(fields.find(field => field.prop === 'credential_content_secret').component, 'yaml-editor');
  assert.deepEqual(visible(defaults), ['kubeconfig_command', 'credential_content_secret']);
  const monitor = { ...defaults, credential_type: 2 };
  assert.deepEqual(visible(monitor), ['monitor_auth', 'monitor_token']);
  assert.deepEqual(visible({ ...monitor, monitor_auth: 'basic' }), ['monitor_auth', 'monitor_username', 'monitor_password']);
});

test('监控 Token 提交为认证 JSON，兼容 Bearer 前缀和已有 JSON，不提交表单辅助字段', () => {
  const monitor = { ...clusterCredentialForm.defaults, credential_type: 2, credential_content_secret: 'unused' };
  for (const value of ['demo.header.sig', 'Bearer demo.header.sig', '{"token":"demo.header.sig"}']) {
    const payload = clusterCredentialPayload({ ...monitor, monitor_token: value });
    assert.equal(payload.credential_content_secret, '{"token":"demo.header.sig"}');
    assert.ok(!Object.keys(payload).some(key => key.startsWith('monitor_')));
  }
});

test('账号密码保持原值，编辑留空保留密文，切换类型不混入其他凭据', () => {
  const monitor = { ...clusterCredentialForm.defaults, id: '7', credential_type: 2, monitor_auth: 'basic' };
  const basic = { ...monitor, monitor_username: 'demo', monitor_password: ' a"b ', monitor_token: 'unused' };
  const payload = clusterCredentialPayload(basic);
  assert.deepEqual(JSON.parse(payload.credential_content_secret), { username: 'demo', password: ' a"b ' });
  assert.ok(!Object.keys(payload).some(key => key.startsWith('monitor_')));
  assert.equal(clusterCredentialPayload(monitor).credential_content_secret, '');
  assert.equal(clusterCredentialPayload({ ...monitor, monitor_auth: 'token' }).credential_content_secret, '');
  const yaml = 'apiVersion: v1\nkind: Config\n';
  assert.equal(clusterCredentialPayload({ ...basic, credential_type: 1, credential_content_secret: yaml }).credential_content_secret, yaml);
});

test('接入配置及数据源使用凭据下拉选择，允许清除可选凭据', () => {
  for (const form of [clusterInfoForm, clusterDataSourceForm]) {
    const field = form.fields.find(item => item.prop === 'credential_id');
    assert.equal(field.component, 'select');
    assert.equal(field.props.filterable, true);
    assert.equal(field.props.clearable, true);
    assert.equal(field.props.valueOnClear, '');
  }
  const field = clusterInfoForm.fields.find(item => item.prop === 'credential_id');
  assert.equal(field.visible({ auth_type: 1 }), true);
  assert.equal(field.visible({ auth_type: 2 }), false);
});
