import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { runInNewContext } from 'node:vm';
import ts from 'typescript';

const app = createRequire(new URL('../apps/admin/package.json', import.meta.url));
const system = dirname(app.resolve('@liujitcn/kratos-admin-system'));
const core = dirname(app.resolve('@liujitcn/kratos-admin-core'));
const pages = [
  ['language', 'BaseLanguage'],
  ['i18n-custom', 'BaseI18nCustom'],
  ['redact-rule', 'BaseRedactRule'],
  ['redact-storage-policy', 'BaseRedactStoragePolicy'],
  ['redact-output-policy', 'BaseRedactOutputPolicy'],
  ['script', 'BaseScript'],
  ['oauth-client', 'OauthClient'],
  ['tenant-project-grant', 'BaseTenantProjectGrant']
];

// 只执行 Core 中的取消处理函数，不初始化界面和语言环境。
const confirmSource = readFileSync(join(core, 'utils/confirmAction.ts'), 'utf8');
const confirmAst = ts.createSourceFile('confirmAction.ts', confirmSource, ts.ScriptTarget.Latest, true);
const helper = confirmAst.statements.find(node => ts.isFunctionDeclaration(node) && node.name?.text === 'handleConfirmDismissal');
assert.ok(helper);

/** 从实际组件提取删除处理器，避免加载整个页面或接触真实数据。 */
function deleteHandler(page) {
  const source = readFileSync(join(system, 'views/base', page, 'index.vue'), 'utf8');
  const script = source.match(/<script setup lang="ts"[^>]*>([\s\S]*?)<\/script>/)?.[1];
  assert.ok(script);
  const ast = ts.createSourceFile('page.ts', script, ts.ScriptTarget.Latest, true);
  const handler = ast.statements.find(node => ts.isFunctionDeclaration(node) && ['deleteItems', 'handleDelete'].includes(node.name?.text));
  assert.ok(handler);
  const code = `${helper.getText()}\n${handler.getText()}\n${handler.name.text}`;
  return ts.transpileModule(code, { compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.CommonJS } }).outputText;
}

for (const [page, service] of pages) {
  test(`${page} 取消和关闭不删除，确认后才调用接口并保留请求错误`, async () => {
    const code = deleteHandler(page);
    const failure = new Error('请求失败');
    const requests = [];
    const api = { [`Delete${service}`]: async data => { requests.push(data); throw failure; } };
    const run = action => runInNewContext(code, {
      exports: {},
      confirmAction: () => action === 'confirm' ? Promise.resolve() : Promise.reject(action),
      t: key => key,
      [`def${service}Service`]: api
    })({ id: '7', policies: [{ id: '7' }], tenant_id: 1, subject_type: 2, subject_id: 3 });
    await run('cancel');
    await run('close');
    await assert.rejects(run(failure), error => error === failure);
    assert.deepEqual(requests, []);
    await assert.rejects(run('confirm'), error => error === failure);
    const expected = page === 'tenant-project-grant' ? { tenant_id: 1, subject_type: 2, subject_id: 3 } : { id: '7' };
    assert.deepEqual(structuredClone(requests), [expected]);
  });
}

test('接口文档展开操作时保留宿主的 hash 路由', () => {
  const source = readFileSync(join(system, 'views/tool/api-doc/index.vue'), 'utf8');
  assert.match(source, /deepLinking:\s*import\.meta\.env\.VITE_ROUTER_MODE === "history"/);
});
