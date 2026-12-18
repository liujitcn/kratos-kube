# @local/kratos-taro-app 应用宿主

私有 Taro React 宿主负责选择模块并提供 H5 与微信小程序的构建入口。

| 入口 | 职责 |
| --- | --- |
| [src/module-manifest.ts](src/module-manifest.ts) | 装配 core、system 和本地 Manager |
| [src/pages/bootstrap](src/pages/bootstrap) | 固定启动页 |
| [config/index.ts](config/index.ts) | 平台构建、输出目录、H5 代理和 HTTPS 配置 |
| [scripts/run-taro.mjs](scripts/run-taro.mjs) | 启动 runner，构建期间装配模块页面及静态资源 |

新增业务页面在 [Manager 模块](../../packages/modules/manager/README.md)中登记。runner 临时生成其他页面的宿主入口，结束后恢复相关宿主文件。运行命令与产物位置见 [Taro workspace](../../README.md)。

宿主只负责平台入口、模块清单和 runner 配置；业务页面、请求、RPC 和文案统一维护在 Manager 业务包，并与 uni-app 对齐。
