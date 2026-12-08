import { defineKratosAppModule } from '@liujitcn/kratos-uni-app-core/module'
import { LOCALE_MESSAGES } from './locales/generated.mjs'

/** manager 业务模块，注册本地页面与语言资源。 */
export default defineKratosAppModule({
  name: '@manager/uni-app-module',
  pages: {},
  views: {},
  messages: LOCALE_MESSAGES,
})
