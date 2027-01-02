import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { runInNewContext } from 'node:vm';
import ts from 'typescript';

const root = new URL('../packages/modules/manager/src/', import.meta.url);

function execute(source, context) {
  const code = ts.transpileModule(source, {
    compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.CommonJS, esModuleInterop: false }
  }).outputText;
  return runInNewContext(code, context);
}

test('应用运行资源保留部署范围，读取版本时携带预期摘要', () => {
  function api(file) {
    const source = readFileSync(new URL(`api/manager/admin/v1/${file}.ts`, root), 'utf8');
    const exports = {};
    execute(source, { exports, require: () => ({ default: config => config }) });
    return exports;
  }
  const resource = api('resource_info').resourceInfoService.PageResourceInfo({ application_deployment_id: '42' });
  assert.equal(resource.params.application_deployment_id, '42');
  const version = api('cluster_service').clusterServiceService.GetClusterServiceVersion({ id: '9', expected_digest: 'revision' });
  assert.equal(version.params.expected_digest, 'revision');
});

/** 执行组件自己的请求处理器，控制响应顺序。 */
function componentActions(path, names, context) {
  const source = readFileSync(new URL(path, root), 'utf8');
  const script = source.split('<script setup lang="ts">')[1].split('</script>')[0];
  const ast = ts.createSourceFile('table.ts', script, ts.ScriptTarget.Latest, true);
  const handlers = ast.statements.filter(node => ts.isFunctionDeclaration(node) && names.includes(node.name.text));
  return execute(`${handlers.map(node => node.getText()).join('\n')}\n({${names.join(',')}})`, context);
}

function table(context) {
  return componentActions('components/resources/KubeTable.vue', ['openForm', 'clearForm', 'openDetail', 'submit', 'remove'], context);
}

test('异步读取新 YAML 时不能沿用旧清单的预览结果', async () => {
  const file = Promise.withResolvers();
  const context = {
    form: { manifest_content_secret: 'old' }, fileRevision: 0, formVisible: { value: true },
    previewVisible: { value: false }, importPreview: { value: [] },
    api: { PreviewClusterServiceManifest: async request => ({ resources: [request.manifest_content_secret] }) }
  };
  const actions = componentActions('components/applications/ApplicationManagement.vue', ['invalidatePreview', 'readFile', 'previewManifest'], context);
  const pending = actions.readFile({ target: { files: [{ text: () => file.promise }] } });
  await actions.previewManifest();
  file.resolve('new');
  await pending;
  assert.equal(context.form.manifest_content_secret, 'new');
  assert.equal(context.importPreview.value.length, 0);
  assert.equal(context.previewVisible.value, false);
  await actions.previewManifest();
  assert.equal(context.importPreview.value[0], 'new');
});

test('编辑和详情响应乱序时保留当前表单和抽屉，旧保存不能关闭新表单', async () => {
  const slow = Promise.withResolvers();
  const saving = Promise.withResolvers();
  const context = {
    props: { config: { title: 'resource_info', get: id => id === 'slow' ? slow.promise : { id },
      edit: { defaults: { id: '' }, save: () => saving.promise } } },
    formRevision: 0, detailRevision: 0, form: {}, canEdit: { value: true },
    formVisible: {}, detailVisible: {}, detail: {}, actionResult: {}, submitError: {}, saving: {},
    ElMessage: { success: key => key }, t: key => key, table: {}
  };
  const actions = table(context);
  const first = actions.openForm('slow');
  const detail = actions.openDetail('slow');
  await actions.openForm();
  await actions.openDetail('new');
  slow.resolve({ id: 'slow' });
  await Promise.all([first, detail]);
  assert.equal(context.form.id, '');
  assert.equal(context.detail.value.id, 'new');
  const submitted = actions.submit();
  await actions.openForm('next');
  saving.resolve();
  await submitted;
  assert.equal(context.formVisible.value, true);
  assert.equal(context.form.id, 'next');
});

test('删除确认含编号，取消或授权失效时不删除', async () => {
  const calls = [];
  const context = {
    props: { config: { edit: { remove: id => calls.push(id) } } }, canDelete: { value: true },
    t: key => key, table: {}, handleConfirmDismissal: reason => assert.equal(reason, 'cancel'),
    confirmAction: message => { assert.match(message, /#42/); return Promise.reject('cancel'); }
  };
  const actions = table(context);
  await actions.remove('42');
  context.confirmAction = async () => { context.canDelete.value = false; };
  await actions.remove('42');
  assert.deepEqual(calls, []);
  context.canDelete.value = true;
  context.confirmAction = async () => true;
  await actions.remove('42');
  assert.deepEqual(calls, ['42']);
});
