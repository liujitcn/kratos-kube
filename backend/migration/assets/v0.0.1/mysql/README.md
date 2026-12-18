# MySQL 初始化与迁移

业务表通过 `internal/data.Models()` 注册 GORM 模型，启动时按 `data.yaml` 的 `enable_migrate` 设置执行自动建表或迁移。业务 SQL 以 `kratos-kube-backend` 模块嵌入服务，由 Core 在底座 admin 迁移之后执行。[模型注册](../../../../internal/data/init.go) · [迁移注册](../../../../internal/module/resources.go)

## v0.0.1 脚本

| 脚本 | 职责 |
| --- | --- |
| [default_data.up.sql](default_data.up.sql) | 初始化两端菜单和权限、采集任务和告警消息分类 |
| [default_data_update.up.sql](default_data_update.up.sql) | 更新底座的品牌配置、首页、登录选项、界面协议和默认授权 |
| [tenant_cluster.up.sql](tenant_cluster.up.sql) | 将底座项目管理、切换和授权切换为集群语义，初始化接入入口及相关权限 |
| [tenant_cluster_operations.up.sql](tenant_cluster_operations.up.sql) | 调整集群管理菜单、接入操作及命名空间、节点和运行状态入口 |
| [简体中文](i18n.zh-CN.up.sql) · [英文](i18n.en-US.up.sql) · [日文](i18n.ja-JP.up.sql) · [繁体中文](i18n.zh-TW.up.sql) | 维护菜单、按钮、任务、品牌与协议的 `base_i18n.target_key` 译文 |

## 更新和核对

- 修改前读取后端 `Version`，在当前版本目录内按用途向现有脚本末尾追加。译文覆盖同一批翻译目标，保持四语顺序一致。 [后端迁移规则](../../../../AGENTS.md)
- 已记录 `v0.0.1` 的库会跳过该版本。结合现有业务权限和自定义文案，在测试环境审阅并应用所需补充语句，随后核对管理端菜单与移动端路由、启动期 API 和 Casbin 同步结果。
- 写入集群接入配置前，核对租户项目与 `cluster_info` 的对应关系。发现同一项目下存在多条未删除配置时，按实际集群归属整理项目和授权。涉及脚本中的固定字典、菜单和配置 ID 时，先核对现有记录。
- 用 `make i18n-check i18n-verify` 验证语言包、译文和 OpenAPI。代码生成器预览需要从源码仓库根目录或 `backend/` 启动服务，业务模块选“集群管理（`manager`）”。 [开发与验证](../../../../../docs/开发与验证.md)

## 迁移边界

- 保留历史版本目录和已经发布的 SQL，不通过修改旧语句修复线上数据。
- 新增表、索引、菜单、权限、任务、默认配置和译文时，保持 SQL 的依赖顺序；先写被引用的数据，再写引用它的数据。
- MySQL 迁移是当前仓库唯一维护的业务数据库迁移资产。其他数据库或部署平台的迁移由对应项目负责，不在本目录补建未验证的脚本。
- 迁移回滚不通过删除历史 SQL 实现；如需回滚，先在独立环境准备可审计的补偿 SQL，再由部署平台按版本执行。
