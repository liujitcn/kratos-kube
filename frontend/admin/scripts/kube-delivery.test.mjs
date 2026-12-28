import assert from 'node:assert/strict';
import test from 'node:test';
import { applicationDetail, deliveryFields } from '../packages/modules/manager/src/components/applications/delivery.ts';
import { pageRequest } from '../packages/modules/manager/src/components/shared/types.ts';

test('集群发现应用只按交付视图筛选，不附加默认资源分类', () => {
  for (const delivery_view of ['manifest', 'helm', 'gitops', 'all']) {
    const request = pageRequest({ delivery_view });
    assert.equal(request.delivery_view, delivery_view);
    assert.equal(request.category, undefined);
  }
});

test('公共分页保留显式筛选，不沿用异常项的分类和级别默认值', () => {
  assert.equal(pageRequest().category, undefined);
  assert.equal(pageRequest().severity, undefined);
  assert.equal(pageRequest({ category: 3 }).category, 3);
  assert.equal(pageRequest({ severity: 2 }).severity, 2);
});

test('应用详情兼容服务端省略空的版本与部署列表', () => {
  const application = { id: '1' };
  const versions = [{ id: 'v1', status: 2 }];
  const deployments = [{ id: 'd1' }];
  assert.deepEqual(applicationDetail({ application }), { application, versions: [], deployments: [] });
  assert.deepEqual(applicationDetail({ application, versions }), { application, versions, deployments: [] });
  assert.deepEqual(applicationDetail({ application, deployments }), { application, versions: [], deployments });
  assert.deepEqual(applicationDetail({ application, versions, deployments }), { application, versions, deployments });
});

test('应用交付列表显示实际同步状态与修订版本', () => {
  assert.deepEqual(deliveryFields({ api_group: 'argoproj.io', labels: '{"app.kubernetes.io/version":"2.7.0"}', summary: '{"phase":"OutOfSync","revision":"a92f4c1"}' }), {
    delivery_method: 'GitOps', delivery_source: 'Argo CD', delivery_version: '2.7.0', delivery_sync_status: 'OutOfSync', delivery_revision: 'a92f4c1',
  });
  assert.deepEqual(deliveryFields({ api_group: 'helm.storage', labels: '', summary: '{"phase":"deployed","revision":"5"}' }), {
    delivery_method: 'Helm', delivery_source: 'Helm', delivery_version: '', delivery_sync_status: 'deployed', delivery_revision: '5',
  });
});

test('兼容缺少交付观测字段的历史资源', () => {
  assert.deepEqual(deliveryFields({ api_group: 'apps', labels: '', summary: '{"helm_release":"payment"}' }), {
    delivery_method: 'Helm', delivery_source: 'payment', delivery_version: '', delivery_sync_status: '', delivery_revision: '',
  });
  assert.deepEqual(deliveryFields({ api_group: 'apps', labels: 'invalid', summary: '{"phase":"Running"}' }), {
    delivery_method: 'Manifest', delivery_source: 'Manifest', delivery_version: '', delivery_sync_status: '', delivery_revision: '',
  });
});

test('Helm 发布显示 Chart 来源、应用版本及修订号', () => {
  assert.deepEqual(deliveryFields({ api_group: 'helm.storage', labels: '', summary: '{"chart_name":"nginx","chart_version":"15.2.0","app_version":"1.25.3","revision":"2","phase":"deployed"}' }), {
    delivery_method: 'Helm', delivery_source: 'nginx 15.2.0', delivery_version: '1.25.3', delivery_sync_status: 'deployed', delivery_revision: '2',
  });
});
