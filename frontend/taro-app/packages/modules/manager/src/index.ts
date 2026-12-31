import { defineKratosTaroModule } from '@liujitcn/kratos-taro-app-core'
import { managerPages } from './pages'
import { LOCALE_MESSAGES } from './locales/generated'

/** manager 业务模块。 */
export const managerModule = defineKratosTaroModule({
  name: '@manager/taro-app-module',
  pages: managerPages,
  views: {},
  messages: LOCALE_MESSAGES,
})
