# @manager/uni-app-module 监控业务包

运行时模块名为 `kube`。通过 `manager/app/v1` 查询可见集群、监控、资源、事件、变更和告警。语言键使用 `kube.*`。

- 在 `src/views/pages/kube` 维护 `.uvue` 页面，复用 `MonitorPage.uvue` 以及本模块的图表和主题。 [页面目录](src/views/pages/kube)
- 页面、稳定 `viewKey` 与图标在 `src/index.mjs` 注册，宿主据此生成入口。 [注册文件](src/index.mjs)
- 监控请求封装在 `src/api/monitor.ts`，RPC 类型取自 `src/rpc`。 [监控 API](src/api/monitor.ts)

从仓库根目录运行 `make -C frontend ts-uni-app` 和 `make -C frontend check-uni-app`。修改页面装配时与 Taro 同步核对入口、图标和空数据状态。 [uni-app 开发规则](../../../AGENTS.md) · [Taro 对应模块](../../../../taro-app/packages/modules/manager/README.md)

该业务包只实现移动端查询和展示，权限范围由 `manager/app/v1` 后端服务决定；需要管理端配置、发布或高风险操作时，应回到管理端业务包处理。整体边界见[功能总览](../../../../../docs/功能总览.md)。
