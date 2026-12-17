# kratos-kube 云原生集群管理平台

kratos-kube 基于 kratos-admin `v0.1.34`，提供 Kubernetes 多集群接入、资源盘点、状态监控和日常运维。管理端负责集群配置、权限和运维操作，uni-app 与 Taro 提供移动端监控查询。

| 目录 | 职责 |
| --- | --- |
| [backend](backend/README.md) | Go 服务、管理端与移动端 Proto、采集任务和 MySQL 迁移 |
| [frontend/admin](frontend/admin/README.md) | Vue 3 管理后台 |
| [frontend/uni-app](frontend/uni-app/README.md) | uni-app x 监控端，包含 H5、微信小程序及 App 构建目标 |
| [frontend/taro-app](frontend/taro-app/README.md) | Taro React 监控端，包含 H5 和微信小程序构建目标 |
| [docs](docs/文档索引.md) | 架构、启动、开发和部署指南 |

## 开始开发

本地启动需要先准备 MySQL、Redis 和密钥配置。Go 版本以 `backend/go.mod` 为准。前端使用 Node.js 24 和 pnpm 10.33.4。完整步骤见[本地运行指南](docs/本地运行.md)。

```bash
make -C backend init
make -C frontend init
make -C backend run-only
```

在另一终端执行 `make -C frontend run-h5`，可同时启动三端 Web 开发服务。执行 `make build-frontend` 后，可从后端 HTTP 服务访问三端静态页面。

```bash
make gen I18N_OFFLINE=1
make check
```

生成顺序、国际化、迁移和跨端验证见[开发与验证指南](docs/开发与验证.md)。Docker、Kubernetes 部署和版本发布见[构建与部署指南](docs/deploy/构建与部署.md)。
