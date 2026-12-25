# 初始化与迁移

业务表通过 `internal/data.Models()` 注册 GORM 模型，启动时按 `data.yaml` 的 `enable_migrate` 设置执行自动建表或迁移。业务 SQL 以 `kratos-kube-backend` 模块嵌入服务，由 Core 在底座 admin 迁移之后执行。[模型注册](../../../internal/data/init.go) · [迁移注册](../../../internal/module/resources.go)

## 当前脚本

`v0.0.1` 同时提供 `mysql/` 与 `postgres/` 两套方言脚本，文件名、分块结构与数据内容保持一致，仅保留各自数据库方言差异；下表的 `*/` 表示两种方言目录下的同名文件。

| 数据库 | 文件 | 作用 |
| --- | --- | --- |
| MySQL、PostgreSQL | `*/default_data.up.sql` | 初始化管理端与移动端菜单权限、AI 快捷提问、集群任务、告警消息分类、自定义界面文案、字典项及 AI 输入表单工具接口；数据写入只含 `INSERT`。 |
| MySQL、PostgreSQL | `*/default_data_update.up.sql` | 维护 `kratos-admin` 底座存量库的品牌与登录页配置、首页与集群菜单、默认角色授权、应用接口提示词及菜单译文；数据变更只含 `UPDATE`。 |
| MySQL、PostgreSQL | `*/i18n.en-US.up.sql` | 初始化 `en-US` 的 `base_i18n` 翻译数据。 |
| MySQL、PostgreSQL | `*/i18n.ja-JP.up.sql` | 初始化 `ja-JP` 的 `base_i18n` 翻译数据。 |
| MySQL、PostgreSQL | `*/i18n.zh-TW.up.sql` | 初始化 `zh-TW` 的 `base_i18n` 翻译数据。 |

当前纳入迁移资源的 `.up.sql` 文件共有 10 个：MySQL 5 个、PostgreSQL 5 个。`tenant_cluster.up.sql`、`tenant_cluster_operations.up.sql` 以及 `v0.0.2` 的初始化和更新脚本已合并到 `default_data.up.sql` 与 `default_data_update.up.sql`，不再单独维护；翻译脚本仅保留 `en-US`、`ja-JP` 和 `zh-TW` 三种语言。

所有脚本统一采用「按块组织、块间空一行、块内无注释与空行、每条 SQL 独占一行」的排版，块首以 `-- <表名|target_key> 中文说明` 标注，块按名称字典序排列；`default_data.up.sql` 与 `default_data_update.up.sql` 按表名分块，`i18n.<locale>.up.sql` 按 `target_key` 分块且块内按 `target_id` 升序。MySQL 脚本以 `SET NAMES utf8mb4;` 开头，其余语句的数据、固定 ID 与 PostgreSQL 脚本一一对应。

## SQL 内容概览

### `default_data.up.sql`

包含新环境所需的默认种子数据，全部为幂等 `INSERT`，按表名分块涉及：

- `ai_shortcut`：初始化租户 `1` 的 5 个 AI 快捷提问，包括集群健康概览、最近异常项、工作负载排查、扩缩容或重启、YAML 部署应用。
- `base_api`：初始化 AI 请求结构化输入表单工具 `manager_admin_ai_request_input_form` 的提示词。
- `base_dict_item`：初始化字典 `1280`（集群管理）的 `manager` 字典项 `12802`。
- `base_i18n_custom`：初始化默认租户（`tenant_id=1`）管理端（`site=2`）集群管理相关的 12 个界面文案，每个文案覆盖 `zh-CN`、`zh-TW`、`en-US`、`ja-JP` 四种语言。
- `base_job`：初始化集群资源观测（`1901`）和集群实时采集（`1902`）任务。
- `base_menu`：初始化「集群运维」「资源管理」「应用管理」「可观测性」「运维治理」五大管理端菜单及按钮权限，补充首页下的「异常项」「KubeDiagnostics」入口，并提供移动端集群与交付菜单（`99020000` 分支）。
- `base_message_category`：初始化告警消息分类 `KUBE_ALERT`（`1901`）。

### `default_data_update.up.sql`

该脚本只更新 `kratos-admin` 提供的基础数据，不更新 kratos-kube 自身业务表或脚本自身，也不含 `INSERT` 语句，按表名分块涉及：

- `base_api`：为平台托管应用、版本、发布预检与部署执行相关的 11 个接口补齐 `tool_prompts` 提示词。
- `base_config`：更新管理端（`site=2`）的 `copyright`、`icp`、`sysName`、`watermark` 和移动端（`site=3`）的 `mainTitle`、`subTitle`、`appLogo`、`privacyProtocol`、`serviceProtocol`、`captchaType` 配置。
- `base_i18n`：修正「应用管理」「平台托管应用」「集群发现应用」「全部应用」菜单标题在 `zh-CN`、`en-US`、`zh-TW`、`ja-JP` 四种语言下的译文。
- `base_menu`：调整首页、AppHome、集群管理、集群列表和集群授权等菜单的标题、组件、接口与排序，归档应用发布子菜单层级，追加项目与集群接口授权。
- `base_role`：为默认角色 `tenant`、`mgr` 以 `JSON_MERGE_PRESERVE` 幂等补齐集群运维、资源管理及移动端交付菜单授权。

### `i18n.<locale>.up.sql`

三个语言脚本均写入 `base_i18n`，按 `target_key` 字典序分块、块内按 `target_id` 升序，覆盖以下目标：

- `base_config.value`：系统名称、登录页主副标题等配置值；
- `base_dict_item.label`：字典项名称；
- `base_job.name`：定时任务名称；
- `base_menu.meta.title`：管理端与移动端菜单及页面标题。

每条译文通过 `target_key`、`target_id` 和 `locale` 关联默认数据脚本中的固定记录。新增或调整菜单、配置、字典和任务时，必须同步更新三种语言脚本的对应目标。

## 菜单与固定编号

管理端顶级菜单（`base_menu.parent_id=0`）及移动端入口：

| 编号 | 名称 | 主要范围 |
| --- | --- | --- |
| `80200000` | 集群运维 | 集群列表、集群状态、资源采集、Namespace、节点等。 |
| `80300000` | 资源管理 | 工作负载、网络、存储、配置、自定义资源、拓扑、对比、洞察。 |
| `80400000` | 应用管理 | 平台托管应用、集群发现应用、发布单、Manifest、Helm、GitOps。 |
| `80500000` | 可观测性 | 监控、容量、成本、事件、告警、时间线。 |
| `80600000` | 运维治理 | 证书、升级任务、审计。 |
| `99020000` | 移动端集群 | `99020000` 起共 21 个集群、工作负载、告警、发布与交付菜单。 |

其它固定编号：字典项 `12802` 归属字典 `1280`；集群任务使用 `1901`、`1902`；告警消息分类使用 `1901`；`base_config` 管理端配置使用 `1100`、`1110`、`1120`、`1140`，移动端配置使用 `1200`–`1250`。固定 ID、菜单层级、角色 `menus` 以及 `base_i18n.target_id` 必须保持一致。

## 更新和核对

- 修改前读取后端 `Version`，只修改当前版本目录内已有脚本；新增语句按用途归入对应表分块，保持块字典序、固定 ID 升序与每条 SQL 独占一行，译文同步三种语言。[后端迁移规则](../../../AGENTS.md)
- 新环境按数据库方言依次执行：`default_data.up.sql`、`default_data_update.up.sql`、`i18n.en-US.up.sql`、`i18n.ja-JP.up.sql`、`i18n.zh-TW.up.sql`。
- 已记录 `v0.0.1` 的库会跳过该版本。结合现有业务权限和自定义文案，在测试环境审阅并应用所需补充语句，随后核对管理端菜单与移动端路由、启动期 API 和 Casbin 同步结果。
- 写入集群接入配置前，核对租户项目与 `cluster_info` 的对应关系。发现同一项目下存在多条未删除配置时，按实际集群归属整理项目和授权。涉及脚本中的固定字典、菜单和配置 ID 时，先核对现有记录。
- 用 `make i18n-check i18n-verify` 验证语言包、译文和 OpenAPI。代码生成器预览需要从源码仓库根目录或 `../../..` 启动服务，业务模块选“集群管理（`manager`）”。 [开发与验证](../../../../docs/开发与验证.md)

## 迁移边界

- 保留历史版本目录和已经发布的 SQL，不通过修改旧语句修复线上数据。
- 新增表、索引、菜单、权限、任务、默认配置和译文时，保持 SQL 的依赖顺序；先写被引用的数据，再写引用它的数据。
- MySQL 与 PostgreSQL 迁移同步维护，两套脚本保持相同数据与固定 ID，仅使用各自数据库方言。其他数据库或部署平台的迁移由对应项目负责，不在本目录补建未验证的脚本。
- 迁移回滚不通过删除历史 SQL 实现；如需回滚，先在独立环境准备可审计的补偿 SQL，再由部署平台按版本执行。
