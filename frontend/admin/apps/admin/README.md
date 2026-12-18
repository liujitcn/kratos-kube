# @manager/admin-app 管理端宿主

私有宿主负责初始化 Vue 应用、选择启用模块和配置构建。业务页面与请求位于 [Manager 业务包](../../packages/modules/manager/README.md)。

| 入口 | 职责 |
| --- | --- |
| [src/main.ts](src/main.ts) | 启动管理端 |
| [src/module-manifest.ts](src/module-manifest.ts) · [src/modules.ts](src/modules.ts) | 声明并加载 System、BI、RAG 和 Manager。增加模块时同步宿主依赖与清单。 |
| [vite.config.ts](vite.config.ts) | 根据清单配置模块扫描和构建，产物写入 `backend/web/admin` |
| `.env` 与 `.env.<mode>` | 端口、API、开发代理和生产环境设置。默认开发端口为 `8848`，代理 `/api`、`/events` 与 `/data` 到后端。 |

注册顺序影响显式 `staticViews` 覆盖，普通业务页面按模块名隔离。宿主通过公开包入口装配模块。

在 `frontend/admin/` 执行 `pnpm --filter @manager/admin-app dev`、`pnpm --filter @manager/admin-app type:check` 或 `pnpm --filter @manager/admin-app build`。开发代理和证书配置见[本地运行](../../../../docs/本地运行.md)。

宿主只负责装配和构建，不在此目录新增业务 API 或业务页面；新增 Manager 页面时同步维护业务包视图注册、菜单组件路径、权限和语言资源。
