# Taro 监控端开发规则

- 用 React、TSX 和 Sass。对照 `packages/modules/manager/src/views/pages/kube/clusters/index.tsx`，页面入口委托 `views/components/MonitorPage.tsx`，复用现有图表、主题和 `src/api/monitor.ts`。
- 在模块 `src/pages.ts` 声明页面，在 `src/index.ts` 的 `defineKratosTaroModule` 中登记视图。`src/build.ts` 只描述构建信息，宿主 `apps/taro-app/src/module-manifest.ts` 负责装配，页面入口由 runner 生成。
- 从仓库根目录运行 `make -C frontend check-taro-app`。涉及页面装配或样式时检查 H5 和微信小程序构建。
