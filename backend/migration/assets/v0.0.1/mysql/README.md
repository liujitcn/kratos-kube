# kratos-kube 数据库迁移

业务表通过 `internal/data.Models()` 注册 GORM 模型，启动时自动创建和迁移，设计结构保存在 `docs/database/schema.mysql.sql`。

初始化数据按文件名顺序执行：

- `default_data.up.sql`：管理端、移动端菜单及按钮权限、观测任务、告警消息分类。
- `default_data_update.up.sql`：更新 kratos-admin 已有的系统名称、版权、ICP备案号、水印、移动端首页标题、应用 LOGO、隐私协议、服务条款、登录验证码类型、管理端首页及接口权限、移动端首页接口权限、默认角色授权及应用版本交付权限。
- `tenant_cluster.up.sql`：将底座项目管理、切换及授权统一为集群语义，配置集群自定义国际化、集群接入页面及资源列表授权范围接口。
- `tenant_cluster_operations.up.sql`：将集群管理提升为一级菜单，集群接入配置为集群列表的行操作，命名空间、节点及运行状态为独立子页面，沿用原有授权。
- `i18n.zh-CN.up.sql`：简体中文译文及其他语言生成的源文本。
- `i18n.en-US.up.sql`、`i18n.ja-JP.up.sql`、`i18n.zh-TW.up.sql`：英文、日文及繁体中文译文。

译文使用底座的 `base_i18n.target_key`。业务菜单、按钮和定时任务采用 `INSERT IGNORE` 保留已有译文，管理端首页、品牌配置及移动端协议覆盖底座默认译文。新增菜单时同步维护各语言 SQL。可通过 `python3 scripts/generate_locale_drafts.py --write --sql-only --merge --locale zh-TW` 在仓库根目录增量生成繁体译文。

管理端复用底座首页目录（10000000）和 `/dashboard` 菜单（10010000），首页组件为运维总览，异常资源为首页下的同级菜单。

租户可拥有多个 `base_tenant_project`（集群）。每个项目最多对应一条未删除的 `cluster_info` 接入配置，业务资源继续通过独立的 `cluster_id` 关联。已有库在自动迁移前应核对是否存在重复项目接入配置，并按实际集群归属拆分项目。

管理端已装配 BI 和 RAG，沿用底座的默认菜单、按钮和 BI 助手选项。已有库若曾手工停用相关入口，请按租户授权核对菜单和助手配置。

代码预览需在包含 `backend/go.mod` 和 `frontend/admin` 的源码仓库根目录或其 `backend` 目录启动服务，业务模块选“集群管理”（`manager`）。独立运行目录缺少源码时无法推导生成目标。预览前需检查字段、Proto 及输出路径配置，不要用代码生成覆盖已有业务文件。

已执行 v0.0.1 的库不会自动重放。先核对 `business_module` 字典与 12802 号字典项是否冲突，再按需审核并应用上述脚本末尾的补充语句和四语译文。移动端路径修正不需要放开权限，更新后端后应核对启动期 API 与 Casbin 同步结果。
