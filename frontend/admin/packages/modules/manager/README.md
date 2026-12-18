# @manager/admin-module 管理端业务包

模块名为 `manager`，负责 Kubernetes 集群接入、资源和监控查询、运维、审计及交付页面。管理端使用 `manager/admin/v1` 契约，动态菜单组件路径使用 `manager/<页面>/index`，例如 `manager/clusters/index`。

| 入口 | 职责 |
| --- | --- |
| [src/index.ts](src/index.ts) · [src/module.ts](src/module.ts) | 导出 `managerAdminModule`，收集视图和语言资源 |
| [src/views](src/views) · [src/components](src/components) · [KubeTable](src/components/resources/KubeTable.vue) | 业务页面、集群资源表格和领域组件 |
| [src/api](src/api) · [src/rpc](src/rpc) | 请求封装和生成的 RPC 类型 |
| [src/locales](src/locales) | 四种语言的模块文案 |

扩展资源列表时复用 `KubeTable`、`TableConfig`、`ProTable` 和 `ProDrawer`。`KubeTable` 位于 `src/components/resources/KubeTable.vue`，表格配置类型和共享展示逻辑位于 `src/components/shared`。抽屉通过 `size` 设置宽度，操作按钮沿用既有权限判断。页面经宿主模块视图注册，包的 API 和 RPC 则通过 [package.json](package.json) 中的公开子路径导出。

从仓库根目录运行 `make -C frontend ts-admin` 更新 RPC，运行 `make -C frontend check-admin` 验证改动。 [管理端开发规则](../../../AGENTS.md)

当前页面按集群接入、资源观测、诊断评估、告警、发布交付、审计和集群洞察组织。管理端的功能边界以[功能总览](../../../../../docs/功能总览.md)为准；需要新增接口时，先修改 `backend/api/proto/manager/admin/v1`，再按[开发与验证](../../../../../docs/开发与验证.md)同步生成和检查。
