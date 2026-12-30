import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

const host = new URL('../apps/taro-app/', import.meta.url)
const manager = new URL('../packages/modules/manager/src/', import.meta.url)
const system = new URL('node_modules/@liujitcn/kratos-taro-app-system/src/', host)

test('我的和消息页面由底座模块注册', () => {
  const hostManifest = readFileSync(new URL('src/module-manifest.ts', host), 'utf8')
  const systemModule = readFileSync(new URL('module.ts', system), 'utf8')
  const managerModule = readFileSync(new URL('index.ts', manager), 'utf8')
  const managerPages = readFileSync(new URL('pages.ts', manager), 'utf8')
  assert.match(hostManifest, /moduleManifest = \[[^\]]*\bsystemModule\b/)
  for (const [viewKey, route] of Object.entries({
    PROFILE_HOME: 'pages/my/my',
    MESSAGE_INBOX: 'pagesMember/message/index',
    MESSAGE_DETAIL: 'pagesMember/message/detail',
  })) {
    assert.ok(systemModule.includes(`${viewKey}: '${route}'`))
    assert.ok(existsSync(new URL(`views/${route}.tsx`, system)))
    assert.ok(!managerModule.includes(viewKey), viewKey)
    assert.ok(!managerPages.includes(route), route)
    assert.ok(!existsSync(new URL(`views/${route}.tsx`, manager)), route)
  }
  assert.doesNotMatch(readFileSync(new URL('config/index.ts', host), 'utf8'), /KratosTabBar/)
})
