# 管理端开发规则

- Vue 页面放在 `packages/modules/manager/src/views`。参照 `clusters/index.vue`，由模块的 `src/module.ts` 收集视图，菜单组件路径以 `manager/` 开头。
- 集群资源列表沿用 `src/components/resources/KubeTable.vue` 与 `src/components/shared/types.ts` 中的 `TableConfig`，参考 `src/components/clusters/cluster_status.ts`。复用 `ProTable`、`FormDialog` 和 `ProDrawer`，按现有配置处理搜索、操作权限、表单重置与刷新。样式复用主题变量和 `src/styles/kube-table.scss`。
- API 参考 `src/api/manager/admin/v1/cluster_info.ts`，保留 Proto 层级。修改页面后从仓库根目录运行 `make -C frontend check-admin`。
