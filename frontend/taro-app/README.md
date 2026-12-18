# Taro 监控端 workspace

基于 Taro、React、TypeScript 和 Sass 的移动端工作区，支持 H5 和微信小程序。业务范围与 uni-app 相同。

- [apps/taro-app](apps/taro-app/README.md) 提供平台构建、启动页和模块装配。
- [packages/modules/manager](packages/modules/manager/README.md) 维护集群监控页面、请求和文案。

在本 workspace 执行 `pnpm install` 后，使用 `pnpm dev:h5`、`pnpm dev:mp-weixin`、`pnpm build:h5` 或 `pnpm build:mp-weixin`。H5 生产构建写入 `backend/web/taro-app`，微信小程序产物位于宿主下的 `dist/dev/mp-weixin` 和 `dist/build/mp-weixin`。

H5 使用 `*-h5` 环境文件覆盖对应的基础模式值。微信小程序生产构建前检查 `.env.production` 中的 API 和静态地址，填写目标设备可达的地址。仓库根目录的 `make -C frontend check-taro-app` 执行本端检查。 [本地运行](../../docs/本地运行.md)

移动端使用 `manager/app/v1` 只读查询当前用户可见集群、指标、资源、事件、变更、告警和 Issue，与 uni-app 保持功能和空数据语义对齐。页面、接口和生成流程见[开发与验证](../../docs/开发与验证.md)。
