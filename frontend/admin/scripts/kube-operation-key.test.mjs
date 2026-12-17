import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const componentDir = new URL('../packages/modules/manager/src/components/', import.meta.url);

test('管理端操作入口复用 core 的 generateUUID 生成幂等键', () => {
  const files = [
    ['applications/ApplicationReleaseDialog.vue', 'ApplicationReleaseDialog.vue'],
    ['resources/ManifestCreate.vue', 'ManifestCreate.vue'],
    ['resources/ResourceDetail.vue', 'ResourceDetail.vue'],
  ];
  for (const [file, name] of files) {
    const source = readFileSync(new URL(file, componentDir), 'utf8');
    assert.doesNotMatch(source, /crypto\.randomUUID/, `${name} 不应直接调用 crypto.randomUUID`);
    assert.match(source, /import \{ generateUUID \} from '@liujitcn\/kratos-admin-core\/utils'/, `${name} 应从 core 引入 generateUUID`);
    assert.match(source, /generateUUID\(\)/, `${name} 应使用 generateUUID`);
  }
});
