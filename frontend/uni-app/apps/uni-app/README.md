# @liujitcn/kratos-uni-app 应用宿主

私有宿主装配 core、system 和本地 `@manager/uni-app-module`，提供 H5、微信小程序和 App 的入口。

| 入口 | 职责 |
| --- | --- |
| [main.ts](main.ts) · [App.uvue](App.uvue) | 启动和全局样式 |
| [module-manifest.ts](module-manifest.ts) | 选择模块及装配顺序 |
| [manifest.json](manifest.json) · [vite.config.ts](vite.config.ts) | 平台和 Vite 构建配置 |
| [scripts/generate-pages.mjs](scripts/generate-pages.mjs) | `prepare:x` 生成宿主页入口及 `pages.json` |

新增业务页面后，先在 [Manager 模块](../../packages/modules/manager/README.md)登记页面和视图。宿主的开发和构建脚本会运行 `prepare:x`。运行命令与产物位置见 [uni-app workspace](../../README.md)。

宿主只负责平台入口、模块清单和构建配置；不要在宿主内复制 Manager 的业务请求、页面或语言资源。涉及页面装配时同时核对 Taro 对应入口。
