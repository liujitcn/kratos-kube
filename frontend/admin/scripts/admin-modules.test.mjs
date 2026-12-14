import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import test from 'node:test';
import { adminModuleManifest, adminModulePackages } from '../apps/admin/src/module-manifest.ts';

const host = createRequire(new URL('../apps/admin/package.json', import.meta.url));

test('管理端运行时和 Vite 使用同一份模块清单，每个模块只注册一次', () => {
  const packages = adminModuleManifest.map(item => item.packageName);
  assert.deepEqual(adminModulePackages, packages);
  assert.equal(new Set(packages).size, packages.length);
  for (const name of ['@liujitcn/kratos-admin-system', '@liujitcn/kratos-admin-bi', '@liujitcn/kratos-admin-rag', '@manager/admin-module']) {
    assert.ok(packages.includes(name), name);
  }
});

test('底座知识库、智能问数和 BI 分析菜单均有已安装的页面', () => {
  const views = {
    rag: ['ai-knowledge'],
    bi: ['assistant', 'workbench', 'query', 'card', 'manage', 'source', 'designer', 'dashboard']
  };
  for (const [module, pages] of Object.entries(views)) {
    for (const page of pages) host.resolve(`@liujitcn/kratos-admin-${module}/views/${page}/index.vue`);
  }
});
