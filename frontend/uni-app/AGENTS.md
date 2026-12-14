# uni-app 监控端开发规则

- 用 Vue 3 和 `.uvue`。对照 `packages/modules/manager/src/views/pages/kube/clusters/index.uvue`，页面入口委托 `views/components/MonitorPage.uvue`，复用现有图表、主题和 `src/api/monitor.ts`。
- 在模块 `src/index.mjs` 的 `defineKratosAppModule` 中同步登记 `pages` 和 `views`。宿主 `apps/uni-app/module-manifest.ts` 负责装配，页面入口由宿主 `prepare:x` 生成。
- 从仓库根目录运行 `make -C frontend check-uni-app`。涉及页面装配或样式时检查 H5 和微信小程序构建，注意 uni-app x 的样式限制。
