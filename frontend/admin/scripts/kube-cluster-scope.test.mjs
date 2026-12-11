import assert from 'node:assert/strict';
import test from 'node:test';
import { clusterCredentialForm, clusterInfoForm, clusterDataSourceForm } from '../packages/modules/manager/src/components/kube/forms.ts';
import { scopedClusterTable } from '../packages/modules/manager/src/components/kube/scoped-cluster-table.ts';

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

test('凭据表单仅在 Kubeconfig 类型下展示获取命令', () => {
  const config = scopedClusterTable({ edit: clusterCredentialForm }, project);
  const field = config.edit.fields.find(field => field.prop === 'kubeconfig_command');
  assert.ok(field);
  assert.equal(field.visible(config.edit.defaults), true);
  assert.equal(field.visible({ ...config.edit.defaults, credential_type: 2 }), false);
  assert.equal('kubeconfig_command' in config.edit.defaults, false);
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
