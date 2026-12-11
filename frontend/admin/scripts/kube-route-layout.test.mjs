import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import test from 'node:test';

const require = createRequire(new URL('../packages/modules/manager/package.json', import.meta.url));
const { parse } = require('vue/compiler-sfc');

// 管理端路由使用 out-in 过渡，页面根节点必须能够触发离场事件。
test('集群列表和接入配置对话框位于同一个页面根元素内', () => {
  const filename = new URL('../packages/modules/manager/src/views/kube/clusters/projects.vue', import.meta.url);
  const { descriptor, errors } = parse(readFileSync(filename, 'utf8'));
  assert.deepEqual(errors, []);
  const roots = descriptor.template.ast.children.filter(node => node.tag);
  assert.equal(roots.length, 1);
  assert.equal(roots[0].tag, 'div');
});
