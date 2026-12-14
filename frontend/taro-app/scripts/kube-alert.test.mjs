import assert from 'node:assert/strict'
import { registerHooks } from 'node:module'
import test from 'node:test'

test('Taro 未选告警级别时不发送 severity，显式级别保持原值', async (t) => {
  const hooks = registerHooks({
    resolve(specifier, context, nextResolve) {
      if (specifier === '@liujitcn/kratos-taro-app-core/utils/http') {
        return { url: 'data:text/javascript,export const http = options => options.data', shortCircuit: true }
      }
      return nextResolve(specifier, context)
    },
  })
  t.after(() => hooks.deregister())
  const { alertRecordService } = await import('../packages/modules/manager/src/api/alert-record.ts')
  const query = { view: 'active_alerts', page_num: 1, page_size: 2 }
  const request = Object.freeze({ ...query, severity: undefined })
  assert.deepEqual(alertRecordService.ListAlert(request), query)
  for (const severity of [1, 2, 3]) {
    assert.deepEqual(alertRecordService.ListAlert({ ...query, severity }), { ...query, severity })
  }
})
