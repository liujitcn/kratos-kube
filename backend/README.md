# kratos-kube 后端

后端是单一 Go 模块 `github.com/liujitcn/kratos-kube/backend`，依赖 kratos-admin 的 `backend` 与 `backend/api`。Go 版本、底座依赖和 Linux/amd64 构建所需的替换以 [go.mod](go.mod) 为准；升级依赖时同步核对生成链路和 Linux/amd64 构建。

| 目录 | 职责 |
| --- | --- |
| [internal/cmd/server](internal/cmd/server) · [internal/module](internal/module) | 服务入口、Wire、业务模块和资源装配 |
| [api/proto/manager](api/proto/manager) | 管理端、移动端和共享 Proto |
| [internal/service](internal/service) · [internal/server](internal/server) | 协议适配及服务注册 |
| [internal/biz](internal/biz) · [internal/data](internal/data) | 业务 Case、租户项目范围、模型和 Repository |
| [internal/task](internal/task) | 资源采集、操作任务和告警处理 |
| [configs](configs) · [MySQL 迁移](migration/assets/v0.0.1/README.md) | 运行配置、初始化数据及译文 |

## 业务边界

- `manager/admin/v1` 面向管理端，负责集群接入、数据源、资源观测、诊断、发布、运维、审计和 集群洞察 页面。
- `manager/app/v1` 为 uni-app 监控页及 uni-app、Taro 的 AI 助手提供授权范围内的集群、指标、资源、事件、变更、告警和异常项查询。
- `internal/task` 负责 Monitor、Collector、资源投影、事件、变更、告警、评估、发布和历史保留清理；Service 不直接承载采集循环。
- 异常项、Topology、Traffic、Vulnerability、GitOps 和交付漂移等 集群洞察 基础能力的具体边界见[集群洞察与智能排障能力](../docs/集群洞察与智能排障能力.md)。

## 启动与开发

在 `backend/` 下执行 `make init` 安装工具，使用 `make run-only` 运行服务。配置、依赖和前端联调见[本地运行](../docs/本地运行.md)。

`make gen` 刷新后端产物。涉及接口调用方时，从仓库根目录运行 `make gen I18N_OFFLINE=1`，同步 Vue 管理端和 uni-app 的 RPC 与多语言 OpenAPI。生成目录下的 Go、OpenAPI 和 RPC 文件只能通过项目命令更新。编写 Case、注册服务和更新迁移时，遵循[后端开发规则](AGENTS.md)。

## 智能问数与 AI 快捷助手

新版后端启动后会注册移动端只读工具。数据源、快捷入口和业务提示词由[预设命令](internal/cmd/ai-presets)通过底座管理接口安装，适用于新库和已有环境。应用启动不会改写管理员配置。

在 `backend/` 下运行。用默认租户的平台管理员登录，将短期访问令牌通过环境变量 `KUBE_AI_TOKEN` 传给命令。地址使用后端根地址，远程服务须使用 HTTPS。以下示例使用本机默认端口。

```bash
go run ./internal/cmd/ai-presets -endpoint http://127.0.0.1:7001
go run ./internal/cmd/ai-presets -endpoint http://127.0.0.1:7001 -apply
unset KUBE_AI_TOKEN
```

第一条命令只预览。第二条依次更新平台工具提示词、配置当前租户的数据源、创建快捷入口。各接口独立提交，中断后可重跑。已有同名入口、已保存的模型和工具开关保持原状。停用工具时，依赖它的入口对用户隐藏。安装期间请避免同时编辑工具提示词，接口编辑不支持版本锁。

| 使用场景 | 统计口径与权限 |
| --- | --- |
| 集群台账、应用台账、异常项 | 使用 `default` 数据库客户端。按租户和项目关联，支持单项目和多项目授权。异常项按条计，累计发生次数另列。 |
| 集群健康、资源存量、告警、事件、变更 | 观测表缺少独立项目列，底座只向具备全部项目权限的用户开放这些源。资源数扣除已移除记录，事件按最后发生时间，变更区分首次观测。报表时区为上海。 |
| 管理端助手 | 在已有入口基础上增加 10 个问数和运维入口。聚合查询使用可见的 BI 数据源，发布、工作负载操作仍受原有确认及审批流程约束。 |
| uni-app 和 Taro 助手 | 共享 10 个只读入口，按用户权限和会话类型过滤。总数取列表的 `total` 或集群概况，趋势取监控采样。仅在允许读取 BI 目录时显示“可用问数数据源”。移动端不调用管理端问数 POST 接口，也不注册原始容器日志工具。 |

安装后可在数据源管理中预览按项目名称分组的集群数，并在两端助手中检查活动告警与异常项。重复预览应显示待补充提示词为零，不再新增已配置的入口。

## 验证

```bash
make check
go vet ./...
```

`make check` 包含 Go 单元测试。要验证数据库行为，请在空的独立 MySQL 测试库中按[初始化说明](migration/assets/v0.0.1/README.md)创建底座及业务表，用环境变量 `KUBE_TEST_MYSQL` 提供带 `parseTime=true` 的测试库 DSN。未设置时跳过数据库用例。用例结束时回滚事务，各包共用固定测试编号，因此串行运行。

```bash
go test -count=1 -p 1 ./...
go test -race -count=1 -p 1 ./internal/task ./internal/biz/manager/... ./internal/stream
```

- [采集与投影](internal/task/monitor_test.go)覆盖租约接管、检查点回滚、异常重算和拓扑边生命周期。
- [应用授权](internal/biz/manager/admin/cluster_service_test.go)、[管理端异常项](internal/biz/manager/admin/issue_test.go)和[移动端异常项](internal/biz/manager/app/issue_test.go)覆盖项目隔离、分页、证据时间范围和处理记录。
- [资源通知](internal/stream/resource_test.go)验证旧队列消息和订阅通道的隔离。真实 Kubernetes、Prometheus 和多实例 Redis 联调需另行验收。

## 数据库兼容性

服务入口注册 MySQL 驱动。仓库另提供 [PostgreSQL 初始化脚本](migration/assets/v0.0.1/postgres)，其执行需要预先创建相应的底座和业务表。资源查询及投影仍使用 MySQL 的 JSON 函数和写入语法，PostgreSQL 脚本验证不代表整个服务支持切换数据库。

新建表由 GORM 模型声明 `uk_collector_checkpoint` 和 `uk_resource_edge` 两个唯一索引。升级旧库前请检查同名索引的唯一性和重复数据，并按[采集与拓扑说明](../docs/集群洞察与智能排障能力.md)核对组合键。现有初始化脚本不会清理历史重复记录或转换同名普通索引。

## 相关文档

- [项目功能总览](../docs/功能总览.md)
- [项目架构](../docs/项目架构.md)
- [开发与验证](../docs/开发与验证.md)
- [构建与部署](../docs/构建与部署.md)
