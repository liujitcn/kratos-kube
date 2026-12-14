# 项目开发规则

## 按改动选择规则
- 修改 Go、Proto、任务或数据库迁移前，先读 [backend/AGENTS.md](backend/AGENTS.md)。
- 修改前端前，先读 [frontend/AGENTS.md](frontend/AGENTS.md)，再读管理端、uni-app 或 Taro 对应的规则。跨端任务同时读取涉及的规则。

## 跨端协作
- 先核对 `manager/admin/v1` 与 `manager/app/v1` 的调用方，再按契约、后端实现、前端请求和页面、菜单权限、迁移和文档的顺序检查改动。保持管理端配置与移动端查询的权限边界。
- 生成产物只用项目命令更新。全量生成和检查分别使用 `make gen`、`make check`。国际化改动运行 `make i18n-check i18n-verify`。
