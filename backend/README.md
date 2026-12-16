# kratos-kube 后端

后端是单一 Go 模块 `github.com/liujitcn/kratos-kube/backend`，依赖 kratos-admin 的 `backend` 与 `backend/api`。当前底座版本、Go 版本以及 Linux/amd64 Tcl 构建所需的 `modernc.org/libc` 替换以 [go.mod](go.mod) 为准。升级相关依赖时应复核该替换并验证 Linux/amd64 构建。

| 目录 | 职责 |
| --- | --- |
| [internal/cmd/server](internal/cmd/server) · [internal/module](internal/module) | 服务入口、Wire、业务模块和资源装配 |
| [api/proto/manager](api/proto/manager) | 管理端、移动端和共享 Proto |
| [internal/service](internal/service) · [internal/server](internal/server) | 协议适配及服务注册 |
| [internal/biz](internal/biz) · [internal/data](internal/data) | 业务 Case、租户项目范围、模型和 Repository |
| [internal/task](internal/task) | 资源采集、操作任务和告警处理 |
| [configs](configs) · [MySQL 迁移](migration/assets/v0.0.1/mysql/README.md) | 运行配置、初始化数据及译文 |

## 启动与开发

在 `backend/` 下执行 `make init` 安装工具，使用 `make run-only` 运行服务。配置准备及访问地址见[本地运行](../docs/本地运行.md)。

`make gen` 刷新后端产物。涉及接口调用方时，从仓库根目录运行 `make gen I18N_OFFLINE=1`，同步三端 RPC 与多语言 OpenAPI。编写 Case、注册服务和更新迁移时，遵循[后端开发规则](AGENTS.md)。

## 验证

```bash
make check
go vet ./...
```

`make check` 已包含 `make test`。测试入口支持通过下列变量接入独立环境，按测试文件中的准备步骤选择对应测试。

| 变量 | 用途 |
| --- | --- |
| `KUBE_TEST_MYSQL` | 观测数据投影、变更和告警生命周期测试，使用独立 MySQL 测试库 |
| `KUBE_TEST_KUBECONFIG` | 本地 Kubernetes 集群或发布记录集成测试，部分测试同时需要 MySQL |
| `KUBE_APPLICATION_TEST_MYSQL` | 应用服务集成测试，和 Kubeconfig 搭配使用 |
| `KUBE_TEST_PROMETHEUS` | 真实 Prometheus 指标查询测试 |

查看[观测 MySQL 测试](internal/task/monitor_mysql_test.go)、[本地集群测试](internal/task/local_cluster_mysql_test.go)、[应用服务测试](internal/biz/manager/admin/cluster_service_test.go)和[指标查询测试](internal/biz/manager/admin/cluster_status_test.go)。相关集成测试按对应配置启用。
