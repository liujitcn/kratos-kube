# 项目开发规则

## 按改动选择规则
- 修改 Go、Proto、任务或数据库迁移前，先读 [backend/AGENTS.md](backend/AGENTS.md)。
- 修改前端前，先读 [frontend/AGENTS.md](frontend/AGENTS.md)，再读管理端、uni-app 或 Taro 对应的规则。跨端任务同时读取涉及的规则。
- 新增、修改或审查前端页面、组件、样式和交互前，必读 [UI 设计规范](docs/design-language.md)，按涉及端的规则和本项目用法验收。

## 跨端协作
- 先核对 `manager/admin/v1` 与 `manager/app/v1` 的调用方，再按契约、后端实现、前端请求和页面、菜单权限、迁移和文档的顺序检查改动。保持管理端配置与移动端查询的权限边界。
- 生成产物只用项目命令更新。全量生成和检查分别使用 `make gen`、`make check`。国际化改动运行 `make i18n-check i18n-verify`。

## 数据库迁移 SQL 规则
- `default_data.up.sql` 和 `i18n.<locale>.up.sql` 只维护新环境初始化数据：使用幂等的单条 `INSERT`，每条 SQL 占一行；除 MySQL 会话级 `SET` 外，不得写 `UPDATE`、`DELETE` 或 `TRUNCATE`。已有环境的兼容性修改只能写入 `default_data_update.up.sql`；该脚本只能更新 kratos-admin 提供的初始化数据，不得更新 kratos-kube 自身业务数据或脚本自身。更新语句按表名词典序分块，每个表组保留一行中文注释，且一条 SQL 占一行。
- `default_data.up.sql` 按表名词典序分组，同一表内固定 ID 升序排列，每个表组保留一行中文注释；`i18n.<locale>.up.sql` 按 `target_key` 的表名前缀分块，相同 `target_key` 连续并按 `target_id` 升序，每个分块保留一行中文注释。
- MySQL/PostgreSQL 对应脚本保持数据、分组和顺序一致；Doris、集群或其他独立数据源的 SQL 只能写入对应已有子目录，不得混入默认数据源脚本。不得新增迁移版本或孤立 SQL 文件。
