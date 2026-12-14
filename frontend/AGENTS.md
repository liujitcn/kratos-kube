# 前端通用规则

## 按改动选择规则
- [管理端](admin/AGENTS.md) 负责集群配置与运维，使用 `manager/admin/v1` 接口。页面目录、模块名和语言键遵循现有的 `manager` 约定。
- [uni-app](uni-app/AGENTS.md) 与 [Taro](taro-app/AGENTS.md) 提供移动端监控查询。两端使用 `manager/app/v1`，本地目录为 `packages/modules/manager`，运行时模块名为 `kube`，语言键使用 `kube.*`。改动监控页面时核对两端的 `viewKey`、图标与空数据状态。

## 模块与验证
- 三端各自使用独立的 pnpm workspace。宿主 `apps/*` 负责启动和模块装配。业务代码归属 `packages/modules/manager/src`，通过已安装的公共包复用请求、认证、组件与主题。
- 请求统一放入 `src/api`，类型引用生成的 `src/rpc`。文案使用 `t()`，保持各语言的键与占位符一致。页面改动核对布局、主题、权限与交互。
- 从仓库根目录按需运行 `make -C frontend ts-admin`、`make -C frontend ts-uni-app` 或 `make -C frontend ts-taro-app`。跨端改动可用 `make -C frontend check` 统一检查。
