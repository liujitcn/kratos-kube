import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const root = fileURLToPath(new URL('../packages/modules/manager/src', import.meta.url));
const files = readdirSync(root, { recursive: true }).filter(file => file.endsWith('.vue') || file.endsWith('.ts'));

test('管理端统一使用 ProTable，操作列由组件自适应宽度', () => {
  for (const file of files) {
    const source = readFileSync(join(root, file), 'utf8');
    if (file.endsWith('.vue')) assert.doesNotMatch(source, /<(?:el-table|ElTable|table)(?:\s|>)/, file);
    for (const operation of source.matchAll(/\{\s*prop:\s*["']operation["'][^\n]*/g)) {
      assert.doesNotMatch(operation[0], /\b(?:width|minWidth|maxWidth)\s*:/, file);
      assert.match(operation[0], /cellType:\s*["']actions["']/, file);
    }
  }
});
