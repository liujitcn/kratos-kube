# MySQL 初始化与迁移

## v0.0.2 脚本

| 脚本 | 职责 |
| --- | --- |
| [default_data_update.up.sql](default_data_update.up.sql) | 为管理端顶部 AI 助手初始化 Kubernetes 查询、受控运维和 YAML 应用部署快捷入口，并为自动生成的应用生命周期工具注入幂等业务提示词 |

快捷入口只提交自然语言问题或确认前的排查请求，不绕过 AI Runtime 的工具授权和人工确认流程。YAML 应用部署按资源预览、应用/版本确认、部署预检、部署确认和执行结果查询闭环处理。

工具提示词按 `base_api.operation` 与 `base_api.tool_name` 精确定位，使用 `JSON_CONTAINS` 防止重复追加；API 同步完成后执行本脚本即可覆盖自动生成工具的默认描述，同时保留管理员已有提示词。
