# @manager/taro-app-module 监控业务包

运行时模块名为 `kube`。通过 `manager/app/v1` 查询可见集群、监控、资源、事件、变更和告警。语言键使用 `kube.*`。

- 在 `src/views/pages/kube` 维护 React TSX 页面，复用 `MonitorPage.tsx` 以及本模块的图表和主题。 [页面目录](src/views/pages/kube)
- 在 `src/pages.ts` 声明页面，在 `src/index.ts` 注册稳定 `viewKey`。`src/build.ts` 提供 runner 使用的模块构建信息。 [页面清单](src/pages.ts) · [运行时入口](src/index.ts) · [构建入口](src/build.ts)
- 监控请求封装在 `src/api/monitor.ts`，RPC 类型取自 `src/rpc`。 [监控 API](src/api/monitor.ts)

从仓库根目录运行 `make -C frontend ts-taro-app` 和 `make -C frontend check-taro-app`。修改页面装配时与 uni-app 同步核对入口、图标和空数据状态。 [Taro 开发规则](../../../AGENTS.md) · [uni-app 对应模块](../../../../uni-app/packages/modules/manager/README.md)

该业务包只实现移动端查询和展示，权限范围由 `manager/app/v1` 后端服务决定；管理端专属的集群配置、发布和高风险运维操作不在本端复制。整体边界见[功能总览](../../../../../docs/功能总览.md)。
