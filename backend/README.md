# kratos-kube 后端

后端依赖 `kratos-admin` 的 `backend` 和 `backend/api` 模块，版本均为 `v0.1.31`。服务入口、业务代码、Proto 和生成文件属于同一个 Go 模块 `github.com/liujitcn/kratos-kube/backend`。

Go 主模块不会继承依赖中的 `replace`。本项目在 `go.mod` 中同步了底座对 `modernc.org/libc` 的版本替换，以兼容 `modernc.org/tcl` 在 Linux/amd64 上的编译。升级这两个依赖时请复核替换规则并重新构建该平台的二进制。

## 结构

```text
api/proto
internal/{biz,data,service,server,task,module}
configs
migration/assets/v0.0.1/mysql
scripts
Makefile
```

每个业务模块都可以拥有自己的 Proto、模型、Service、Server、Task、国际化、OpenAPI 和迁移资源。`internal/module` 负责汇总各层 ProviderSet。

## 配置和启动

```bash
make init
make run-only
```

配置文件位于 `configs`。运行前准备数据库、缓存和密钥服务，并通过环境变量或 Secret Manager 注入敏感凭据。

## 开发命令

```bash
make gen
make check
make test
make build
make package-binary
```

`make package-binary` 默认输出 `dist/kratos-kube-backend-linux-amd64.tar.gz`，包含服务程序、运行配置和迁移资源。需要同时更新三端 RPC 和多语言 OpenAPI 时，在仓库根目录执行 `make gen I18N_OFFLINE=1`，再执行 `make check`。

标准单表 CRUD 使用管理端代码生成器维护模型、数据层依赖、接口、页面和服务注册，并执行 Go、OpenAPI、脱敏、TypeScript 和 Wire 生成命令。业务表通过 `internal/data.Models()` 注册生成模型，启用 `enable_migrate` 后由 GORM 自动建表。迁移脚本放入 `migration/assets/v0.0.1/mysql`，`default_data.up.sql` 初始化业务数据，`default_data_update.up.sql` 更新底座数据，`i18n.<locale>.up.sql` 按语言初始化菜单、任务及品牌译文。设计表结构保存在 `docs/database/schema.mysql.sql`，GORM 生成命令会同步其中的默认值、时间精度与检查约束。

## 移动端监控

移动端监控使用 `cluster_info` 中已启用的租户项目集群。启动后由底座定时任务 `manager.kube.Monitor` 采集资源状态，默认每两分钟执行一次。移动端的集群、资源和监控接口按认证身份校验租户项目范围。

集群接入方式支持预登记的静态 Kubeconfig 凭据和 InCluster。Kubeconfig 凭据需由服务端使用运行时密钥加密保存，并绑定到同一租户及项目。Prometheus 趋势查询使用 `cluster_data_source` 中启用的数据源配置，共享数据源需配置明确的集群标签和值。移动端仅提供查询入口，接入配置由平台管理员维护。

资源采集以 kube-kit 为基础。ConfigMap、Secret 和 CRD 仅投影元数据，Helm 版本历史使用发布记录元数据。没有成功观测的指标以空数据状态展示。告警规则和告警生命周期保存在业务表中，站内信通过底座消息分类 `KUBE_ALERT` 发布。

### 验证命令

```bash
go test ./...
go vet ./...
cd ../frontend
make check-uni-app check-taro-app
make build-uni-app-h5 build-taro-app-h5
make build-uni-app-mp-weixin build-taro-app-mp-weixin
```

`backend/internal/task/monitor_mysql_test.go` 可通过 `KUBE_TEST_MYSQL` 指向已通过模型自动建表的独立测试库，验证资源投影、变更记录及告警生命周期。
