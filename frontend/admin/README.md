# 管理端 workspace

Vue 3 管理后台负责集群接入、观测和运维。独立的 pnpm workspace 使用 Node.js 24 和 pnpm 10.33.4。

- [apps/admin](apps/admin/README.md) 启动页面、配置 Vite 和装配模块。当前装配 System、BI、RAG 和 Manager。
- [packages/modules/manager](packages/modules/manager/README.md) 维护本项目的集群页面、API、RPC 和文案。

在仓库根目录执行 `make -C frontend run-admin` 启动开发服务，`make -C frontend check-admin` 执行管理端检查，`make -C frontend build-admin` 写入 `backend/web/admin`。在本 workspace 内也可使用 `pnpm dev`、`pnpm type:check`、`pnpm test` 和 `pnpm build`。

私有业务包使用 `pnpm build:package` 构建、`pnpm package` 打包。更新依赖时用 `pnpm install --no-frozen-lockfile` 刷新锁文件，再用 `pnpm install --frozen-lockfile` 校验可重复安装。

环境变量、局域网 HTTPS 和三端联调见[本地运行](../../docs/本地运行.md)。
