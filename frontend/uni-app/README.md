# uni-app 监控端 workspace

基于 uni-app x、Vue 3 和 `.uvue` 的移动端工作区，支持 H5、微信小程序和 uni-app x App 构建。应用负责登录后查询可见集群和监控数据。

- [apps/uni-app](apps/uni-app/README.md) 维护应用入口、平台配置和模块清单。
- [packages/modules/manager](packages/modules/manager/README.md) 维护集群监控页面、请求和文案。

在本 workspace 执行 `pnpm install` 后使用下列命令。统一入口见[本地运行](../../docs/本地运行.md)。

| 目标 | 开发 | 构建 |
| --- | --- | --- |
| H5 | `pnpm dev:h5` | `pnpm build:h5` |
| 微信小程序 | `pnpm dev:mp-weixin` | `pnpm build:mp-weixin` |
| uni-app x App | `pnpm dev:app` | `pnpm build:app` |

H5 生产产物写入 `backend/web/uni-app`。生产非 H5 目标使用 `.env.production`，H5 使用 `.env.production-h5`。独立部署或真机运行时，使用对应环境可达的 API 和静态资源地址。仓库根目录的 `make -C frontend check-uni-app` 执行本端检查。

移动端使用 `manager/app/v1` 只读查询当前用户可见集群、指标、资源、事件、变更、告警和 Issue，不承载管理端集群配置或高风险运维操作。两端业务包和页面装配规则见[项目架构](../../docs/项目架构.md)。
