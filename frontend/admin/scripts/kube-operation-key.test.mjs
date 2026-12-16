import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { webcrypto } from 'node:crypto';
import test from 'node:test';
import { newOperationKey } from '../packages/modules/manager/src/components/kube/operation-key.ts';

const keyPattern = /^[a-zA-Z0-9_-]{1,128}$/;
const uuidV4Pattern = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const componentDir = new URL('../packages/modules/manager/src/components/kube/', import.meta.url);

test('操作幂等键符合后端校验格式且不重复', () => {
  const keys = new Set(Array.from({ length: 50 }, () => newOperationKey()));
  assert.equal(keys.size, 50);
  for (const key of keys) {
    assert.match(key, keyPattern);
    assert.match(key, uuidV4Pattern);
  }
});

test('非安全上下文缺少 crypto.randomUUID 时仍能生成操作幂等键', () => {
  const original = Object.getOwnPropertyDescriptor(globalThis, 'crypto');
  try {
    Object.defineProperty(globalThis, 'crypto', { value: { getRandomValues: buffer => webcrypto.getRandomValues(buffer) }, configurable: true });
    assert.match(newOperationKey(), uuidV4Pattern);
    Object.defineProperty(globalThis, 'crypto', { value: undefined, configurable: true });
    assert.match(newOperationKey(), uuidV4Pattern);
  } finally {
    if (original) Object.defineProperty(globalThis, 'crypto', original);
  }
});

test('管理端操作入口统一通过 newOperationKey 生成幂等键', () => {
  for (const name of ['ApplicationReleaseDialog.vue', 'ManifestCreate.vue', 'ResourceDetail.vue']) {
    const source = readFileSync(new URL(name, componentDir), 'utf8');
    assert.doesNotMatch(source, /crypto\.randomUUID/, `${name} 不应直接调用 crypto.randomUUID`);
    assert.match(source, /newOperationKey\(\)/, `${name} 应使用 newOperationKey`);
  }
});
