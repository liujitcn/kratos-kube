import assert from 'node:assert/strict';
import test from 'node:test';
import { applicationDetail, deliveryFields } from '../packages/modules/manager/src/components/applications/delivery.ts';
import { useVersionPreview } from '../packages/modules/manager/src/components/applications/version-preview.ts';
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

test('复制版本预览保留原始 Secret，成功后用相同内容和预检摘要保存', async () => {
  const requests = [];
  const form = useVersionPreview({
    applicationId: '1',
    deployments: [{ cluster_id: '22', namespace: 'demo', status: 3 }, { cluster_id: '23', namespace: 'old', status: 6 }],
    base: { version: { id: '11' }, resources: [{ identity_hash: 'secret', sensitive: true, manifest: 'redacted' }] },
  }, async request => {
    requests.push(request);
    return { preview: { status: 3, plan_digest: 'ok' } };
  });
  assert.equal(form.canPreview.value, false);
  form.version.value = 'v2';
  form.resources.value.push({ changed: true, raw: 'kind: ConfigMap' });
  assert.equal(await form.saveDraft(), false);
  await form.loadPreview();
  assert.deepEqual(requests[0], {
    id: '', cluster_service_id: '1', base_version_id: '11', expected_digest: '', replace_resources: true,
    version: 'v2', remark: '', cluster_id: '22', namespace: 'demo', preview_only: true, expected_plan_digest: '',
    retained_resource_hashes: ['secret'], manifest_content_secret: 'kind: ConfigMap',
  });
  assert.equal(form.canSave.value, true);
  assert.equal(await form.saveDraft(), true);
  assert.deepEqual(requests[1], { ...requests[0], preview_only: false, expected_plan_digest: 'ok' });
  assert.equal(await form.saveDraft(), false);
});

test('新建版本没有唯一部署目标时需手选，预检失败或缺少摘要均禁止保存', async () => {
  for (const deployments of [[], [{ status: 3 }, { status: 3 }]]) {
    const outcomes = [{ status: 4, message: '预检失败' }, { status: 3 }];
    const form = useVersionPreview({ applicationId: '1', deployments }, async request => {
      assert.equal(request.preview_only, true);
      return { preview: outcomes.shift() };
    });
    form.version.value = 'v1';
    form.resources.value.push({ changed: true, raw: 'kind: ConfigMap' });
    assert.equal(form.canPreview.value, false);
    form.clusterId.value = '1';
    form.namespace.value = 'target';
    await form.loadPreview();
    assert.equal(form.preview.value.message, '预检失败');
    assert.equal(await form.saveDraft(), false);
    await form.loadPreview();
    assert.equal(form.canSave.value, false);
    assert.equal(await form.saveDraft(), false);
  }
});

test('编辑草稿后丢弃过期结果，版本、资源、目标变化或重新预览出错均需再次预检', async () => {
  let failure = false;
  const form = useVersionPreview({
    applicationId: '1', edit: true, deployments: [{ cluster_id: '22', namespace: 'demo', status: 3 }],
    base: { version: { id: '11', digest: 'd1', version: 'v1' }, resources: [{ identity_hash: 'a', manifest: 'one' }] },
  }, async request => {
    assert.equal(request.id, '11');
    assert.equal(request.expected_digest, 'd1');
    assert.equal(request.base_version_id, '');
    if (failure) throw new Error('offline');
    return { preview: { status: 3, plan_digest: 'ok' } };
  });
  const pending = form.loadPreview();
  form.remark.value = 'new';
  await pending;
  assert.equal(form.preview.value, undefined);
  for (const change of [
    () => { form.version.value = 'v2'; },
    () => { form.resources.value[0] = { changed: true, raw: 'two' }; },
    () => { form.resources.value[0].raw = 'three'; },
    () => { form.namespace.value = 'another'; },
    () => { form.clusterId.value = '23'; },
  ]) {
    await form.loadPreview();
    assert.equal(form.canSave.value, true);
    change();
    assert.equal(form.canSave.value, false);
    assert.equal(form.preview.value, undefined);
  }
  assert.equal(form.namespace.value, '');
  form.namespace.value = 'demo';
  await form.loadPreview();
  failure = true;
  await assert.rejects(form.loadPreview(), /offline/);
  assert.equal(form.canSave.value, false);
  failure = false;
  await form.loadPreview();
  failure = true;
  await assert.rejects(form.saveDraft(), /offline/);
  assert.equal(form.canSave.value, false);
  form.resources.value.splice(0, 1);
  assert.equal(form.canPreview.value, false);
});
