# kratos-kube 云原生集群管理平台

`kratos-kube` 的后端、管理端、uni-app 和 Taro 基于 kratos-admin `v0.1.49`，面向 Kubernetes 多集群接入、资源观测、日常运维和智能排障。管理端负责集群配置、权限、诊断和运维操作；uni-app 与 Taro 提供移动端只读监控查询；后端通过周期采集和资源 watch 维护资源、事件、变更、告警、异常项 与拓扑数据。

## 能力范围

- **集群接入**：按租户项目维护 Kubernetes 集群、凭据、Prometheus 数据源和集群级授权。
- **资源观测**：查询资源索引、资源详情、命名空间、节点、工作负载、事件、变更、时间线、指标和告警。
- **运维与交付**：支持资源对比、诊断评估、容量、成本、证书、Helm、GitOps、应用发布、版本和交付漂移查询。
- **智能排障基础**：提供 异常项 生命周期、证据引用、人工处置、基础拓扑、Collector、SSE、只读 MCP 和 JSON/Markdown 证据包。
- **多端访问**：管理端使用 `manager/admin/v1`；uni-app 与 Taro 使用 `manager/app/v1`，三端共享租户项目边界但保持权限契约隔离。

当前功能边界和未完成的真实集群验收见[功能总览](docs/功能总览.md)。

## 仓库结构

| 目录 | 职责 |
| --- | --- |
| [backend](backend/README.md) | Go 服务、Proto、业务 Case、数据层、采集任务和 MySQL 迁移 |
| [frontend/admin](frontend/admin/README.md) | Vue 3 管理后台、集群运维和 集群洞察 页面 |
| [frontend/uni-app](frontend/uni-app/README.md) | uni-app x 监控端，支持 H5、微信小程序和 App |
| [frontend/taro-app](frontend/taro-app/README.md) | Taro React 监控端，支持 H5 和微信小程序 |
| [docs](docs/README.md) | 功能、架构、运行、开发、构建和排障文档 |

## 快速开始

本地启动需要准备 MySQL、Redis、密钥配置、Go、Node.js、pnpm 和 Python。版本及配置细节见[本地运行](docs/本地运行.md)。

```bash
make -C backend init
make -C frontend init
make gen I18N_OFFLINE=1
make -C backend run-only
```

另开终端启动三个 H5 开发服务：

```bash
make -C frontend run-h5
```

完整的生成、检查、构建、打包和 Docker 入口见[开发与验证](docs/开发与验证.md)和[构建与部署](docs/构建与部署.md)。

## 文档入口

- [项目文档](docs/README.md)
- [功能总览](docs/功能总览.md)
- [项目架构](docs/项目架构.md)
- [本地运行](docs/本地运行.md)
- [开发与验证](docs/开发与验证.md)
- [构建与部署](docs/构建与部署.md)
- [集群洞察与智能排障能力](docs/智能排障与集群洞察能力.md)
- [MySQL 初始化与迁移](backend/migration/assets/v0.0.1/README.md)
