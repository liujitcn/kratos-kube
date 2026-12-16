# kratos-kube

项目基于 `kratos-admin v0.1.31`，包含一个后端 Go 模块和管理端、uni-app、Taro 三个前端。业务模块为 `manager`。

## 目录

```text
.
├── backend
│   ├── api/proto
│   ├── internal/{biz,data,service,server,task,module}
│   ├── configs
│   ├── migration/assets/v0.0.1/mysql
│   ├── scripts
│   └── Makefile
├── frontend
│   ├── admin
│   ├── uni-app
│   └── taro-app
├── scripts
├── Makefile
└── README.md
```

前端源码、语言注册和检查构建文件由生成阶段写入；后端业务代码和服务入口属于同一个 Go module。项目只维护自己的业务模块，不修改生成器模板之外的公共运行时。

## 启动与验证

```bash
make -C backend init
make -C frontend init
make -C backend run-only
```

具体配置位于 `backend/configs`。生产环境应替换示例密钥、数据库和缓存连接信息。

在仓库根目录执行全量生成和检查。`I18N_OFFLINE=1` 使用本地翻译资源生成 OpenAPI 文档。

```bash
make gen I18N_OFFLINE=1
make check
```

## 打包与 Docker

`make package` 默认生成 `backend/dist/kratos-kube-backend-linux-amd64.tar.gz` 和三个私有前端模块的本地 npm 包。后端压缩包包含 `bin/server`、`configs` 和 `migration/assets`，排除 `*.dev.yaml`、`*_local.yaml` 和 `root.key`。分发前请核对其余配置中的敏感信息。

`make docker-build` 构建三端 H5 资源，随后通过 Buildx 构建镜像并用 `--load` 加载到本机，默认平台为 `linux/amd64`。镜像以 `kratos` 用户运行，直接启动时默认使用 `prod` 环境。

本地运行前先执行 `make docker-config`。仅当 `backend/runtime/configs` 目录不存在时，该命令才从 `backend/configs` 初始化配置。核对配置后执行 `make docker-run`，该命令只读挂载宿主机配置，默认使用 `APP_ENV=dev`。入口脚本每次启动时覆盖同名静态资源，配置目录可写时只补充缺失文件。

## 国际化

管理端、UniApp 和 Taro 共用 `zh-CN`、`en-US`、`ja-JP`、`zh-TW` 四种语言。请求通过 `Accept-Language` 选择语言，集群观测、评估及操作结果中的平台提示在返回时翻译，审计原文和外部事件不随查看者的语言改写。

- 后端文案直接维护在 `backend/internal/i18n/assets/*.json` 的 `other` 字段中。自定义 Proto 校验提示使用规则 ID 作为键，`zh-CN` 文案须与规则的 `message` 一致。固定业务提示使用 `errorsx.MessageKey` 根据中文原文生成的键。
- 前端业务文案维护在各端 `packages/modules/manager/src/locales/*.json`。执行 `make i18n-sync` 同步前端注册文件，不会改写后端 JSON。再执行 `make i18n-check i18n-verify` 校验语言包、Proto 规则、业务代码和初始化译文。OpenAPI 契约或文案变化时另执行 `make i18n-openapi`。
- 系统名称、移动端主副标题（`1120`、`1200`、`1210`）的默认值和译文直接维护在 `backend/migration/assets/v0.0.1/mysql` 下的 `default_data_update.up.sql` 和 `i18n.<locale>.up.sql` 中。已执行该版本的数据库不会自动重放，更新前请核对自定义值，只执行需要更新的语句。

## 版本发布

```bash
make tag DRY_RUN=1
make tag VERSION=0.0.1
make tag
```

`make tag` 更新 `backend/internal/const/app.go` 的 `Version`，检查国际化、执行后端测试，提交并推送默认分支以及 `vX.Y.Z`、`backend/vX.Y.Z` 两个 tag。不指定版本时依据已有 tag 自动递增，已发布的同一提交只补推缺失的 tag。Docker 镜像默认使用该后端版本作为 tag。前端业务包为私有包，仅支持本地构建和打包。

## 扩展业务模块

新增模块时，在下列目录增加同名业务代码和资源：

```text
backend/api/proto/<module>
backend/internal/{biz,data,service,server,task}/<module>
backend/internal/module
backend/internal/i18n/assets
backend/internal/openapi/assets
backend/migration/assets/v0.0.1/mysql
```

完成 Proto、模型注册、迁移和前端请求后，在仓库根目录执行 `make gen I18N_OFFLINE=1` 和 `make check`。
