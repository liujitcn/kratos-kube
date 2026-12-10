import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { test } from 'node:test'

test('页面生成保留底座与业务模块的导航图标', () => {
  const appRoot = resolve(import.meta.dirname, '..')
  execFileSync(process.execPath, [resolve(import.meta.dirname, 'generate-pages.mjs')])
  const sources = [
    ['node_modules/@liujitcn/kratos-uni-app-core/src/static/tabs', 'home_default.png'],
    ['../../packages/modules/manager/src/static/tabs', 'cluster_default.png'],
    ['../../packages/modules/manager/src/static/tabs', 'cluster_selected.png'],
  ]
  for (const [source, name] of sources) {
    assert.deepEqual(
      readFileSync(resolve(appRoot, 'static/tabs', name)),
      readFileSync(resolve(appRoot, source, name)),
    )
  }
})
