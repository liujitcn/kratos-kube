# 前端通用规则

## 按改动选择规则
- UI 开发与审查必读 [UI 设计规范](../docs/design-language.md)。管理端标准列表和表单复用 `ProTable`、`FormDialog` 与 `ProForm`。移动端顶部使用 `KratosNavBar`，保存与提交使用 `KratosSubmitButton`，通用空状态使用 `KratosEmpty`。已有页面容器或业务封装时按规范复用。
- [管理端](admin/AGENTS.md) 负责集群配置与运维，使用 `manager/admin/v1` 接口。页面目录、模块名和语言键遵循现有的 `manager` 约定。
- [uni-app](uni-app/AGENTS.md) 使用 `manager/app/v1` 提供移动端监控查询，运行时模块名为 `kube`，语言键使用 `kube.*`。改动监控页面时核对 `viewKey`、图标与空数据状态。
- [Taro](taro-app/AGENTS.md) 保留 CLI 生成的空项目，不生成业务 RPC，也不装配 uni-app 的监控页面。

## 模块与验证
- 三端各自使用独立的 pnpm workspace。宿主 `apps/*` 负责启动和模块装配。业务代码归属 `packages/modules/manager/src`，通过已安装的公共包复用请求、认证、组件与主题。
- 请求统一放入 `src/api`，类型引用生成的 `src/rpc`。文案使用 `t()`，保持各语言的键与占位符一致。页面改动核对布局、主题、权限与交互。
- 从仓库根目录按需运行 `make -C frontend ts-admin` 或 `make -C frontend ts-uni-app` 生成业务 RPC。跨端改动可用 `make -C frontend check` 统一检查。
