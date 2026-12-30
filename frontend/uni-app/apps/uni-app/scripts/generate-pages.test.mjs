import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { before, test } from 'node:test'

const appRoot = resolve(import.meta.dirname, '..')

before(() => {
  execFileSync(process.execPath, [resolve(import.meta.dirname, 'generate-pages.mjs')])
})

test('我的和消息页面入口由底座提供', () => {
  const viteConfig = readFileSync(resolve(appRoot, 'vite.config.ts'), 'utf8')
  for (const route of ['pages/my/my', 'pagesMember/message/index', 'pagesMember/message/detail']) {
    const page = readFileSync(resolve(appRoot, `${route}.uvue`), 'utf8')
    assert.ok(page.includes(`from '@liujitcn/kratos-uni-app-system/views/${route}.uvue'`), route)
    assert.ok(page.includes("from '@liujitcn/kratos-uni-app-core/components/KratosTabBar.uvue'"))
  }
  assert.doesNotMatch(viteConfig, /KratosTabBar/)
})

test('页面生成保留底座与业务模块的导航图标', () => {
  const sources = [
    ['node_modules/@liujitcn/kratos-uni-app-core/src/static/tabs', 'home_default.png'],
    ['../../packages/modules/manager/src/static/tabs', 'cluster_default.png'],
    ['../../packages/modules/manager/src/static/tabs', 'cluster_selected.png'],
    ['../../packages/modules/manager/src/static/tabs', 'cluster_default.svg'],
    ['../../packages/modules/manager/src/static/tabs', 'cluster_selected.svg'],
  ]
  for (const [source, name] of sources) {
    assert.deepEqual(
      readFileSync(resolve(appRoot, 'static/tabs', name)),
      readFileSync(resolve(appRoot, source, name)),
    )
  }
})
