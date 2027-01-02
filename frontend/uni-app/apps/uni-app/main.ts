import {
  bootstrapKratosApp,
  initializeAppNavigation,
  pinia,
  registerKratosAppModules,
  registerUserStoreExtension,
} from '@liujitcn/kratos-uni-app-core'
import { createSSRApp } from 'vue'
// #ifdef H5
import { useI18n as useH5I18n } from '@dcloudio/uni-h5'
import { getCurrentLocale } from '@liujitcn/kratos-uni-app-core'
import japanese from './h5-ja-JP.json'
// #endif
import App from './App.uvue'
import { moduleManifest } from './module-manifest'
import '@liujitcn/kratos-uni-app-system'
import '@liujitcn/kratos-uni-app-core/styles/base.scss'
// uni-app x 会隔离页面样式，监控页面与子组件共用这一份带作用域的样式。
import '@manager/uni-app-module/views/components/monitor.scss'

registerKratosAppModules(moduleManifest)
registerUserStoreExtension({
  onLogin: initializeAppNavigation,
  onLogout: initializeAppNavigation,
  onSilentLogout: initializeAppNavigation,
})

/** 创建 uni-app x 宿主实例。 */
export function createApp() {
  const app = bootstrapKratosApp({
    app: App,
    createSSRApp,
    pinia,
    modules: moduleManifest,
  })
  // #ifdef H5
  // uni-app 的原生选择器和弹窗使用独立语言包，默认不含日语。
  const i18n = useH5I18n()
  i18n.add('ja-JP', japanese)
  i18n.setLocale(getCurrentLocale())
  // #endif
  return app
}
