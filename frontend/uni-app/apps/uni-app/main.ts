import {
  bootstrapKratosApp,
  initializeAppNavigation,
  pinia,
  registerKratosAppModules,
  registerUserStoreExtension,
} from '@liujitcn/kratos-uni-app-core'
import { createSSRApp } from 'vue'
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
  return bootstrapKratosApp({
    app: App,
    createSSRApp,
    pinia,
    modules: moduleManifest,
  })
}
