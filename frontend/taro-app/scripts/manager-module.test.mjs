import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'

const root = new URL('../packages/modules/manager/src/', import.meta.url)

/** 在无小程序运行时的环境中读取模块实际注册的页面。 */
function readModule(file, dependencies = {}) {
  const source = readFileSync(new URL(file, root), 'utf8')
  const code = ts.transpileModule(source, {
    compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.CommonJS },
  }).outputText
  const exports = {}
  runInNewContext(code, { exports, require: name => dependencies[name] })
  return exports
}

test('Taro 宿主保留独立的空业务模块，不装配监控页面或业务 RPC', () => {
  const pages = readModule('pages.ts')
  const { managerModule } = readModule('index.ts', {
    '@liujitcn/kratos-taro-app-core': { defineKratosTaroModule: value => value },
    './pages': pages,
    './locales/generated': { LOCALE_MESSAGES: {} },
  })
  const host = readFileSync(new URL('../apps/taro-app/src/module-manifest.ts', import.meta.url), 'utf8')
  assert.ok(host.includes(managerModule.name))
  assert.equal(managerModule.pages, pages.managerPages)
  assert.deepEqual(Object.keys(managerModule.pages), [])
  assert.deepEqual(Object.keys(managerModule.views), [])
  assert.equal(existsSync(new URL('rpc/manager', root)), false)
})
