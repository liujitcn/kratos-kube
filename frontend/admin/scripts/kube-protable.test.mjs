import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import { keyedRows } from '../packages/modules/manager/src/components/shared/table-rows.ts';

const root = fileURLToPath(new URL('../packages/modules/manager/src', import.meta.url));
const files = readdirSync(root, { recursive: true }).filter(file => file.endsWith('.vue') || file.endsWith('.ts'));

test('内嵌表格不能将空字符串作为行键传给 Element Plus', () => {
  const invalid = files.filter(file => file.endsWith('.vue') && /\brow-key\s*=\s*["']\s*["']/.test(readFileSync(join(root, file), 'utf8')));
  assert.deepEqual(invalid, []);
});

test('组合行键区分跨集群同名行和重复观测，不改变原始数据', () => {
  const a = { cluster_id: '1', namespace: 'default' };
  const b = { cluster_id: '2', namespace: 'default' };
  const keys = rows => keyedRows(rows, 'cluster_id', 'namespace').map(row => row.rowKey);
  const first = keys([a, b, a]);
  assert.equal(new Set(first).size, 3);
  assert.deepEqual(keys([b, a]), [first[1], first[0]]);
  assert.deepEqual(keys(undefined), []);
  assert.ok(!('rowKey' in a));
});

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

test('KubeTable 会为仅搜索字段生成搜索配置', () => {
  const source = readFileSync(join(root, 'components/resources/KubeTable.vue'), 'utf8');
  assert.match(source, /const searchOnlyIndex = props\.config\.searchOnly\?\.indexOf\(field\) \?\? -1/);
  assert.match(source, /const searchFields = \[\.\.\.\(props\.config\.search \?\? \[\]\), \.\.\.\(props\.config\.searchOnly \?\? \[\]\)\]/);
});
