# kratos-kube

这是由 `kratos-admin` 生成的项目模板。模板包含一个后端 Go module、三个前端目录、共享脚本、配置、迁移和根 Makefile；业务模块清单为 `manager`。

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
make -C backend test
make -C frontend check
```

具体配置位于 `backend/configs`。生产环境应替换示例密钥、数据库和缓存连接信息。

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

完成 Proto、代码生成、模型注册、迁移和前端 RPC 后，执行 `make -C backend gen`、`make -C backend test` 和 `make -C frontend check`。
