# 后端开发规则

## 协议与实现
- 以 `api/proto/manager/{admin,app}/v1` 为契约源。参照各端的 `cluster_info.proto` 和 `internal/service/manager/<端>/v1/cluster_info.go`。Service 适配协议，Case 处理业务规则和租户项目范围，查询复用 data 层生成的 Repository。
- 新增服务核对 `ProviderSet`、`internal/server/manager/<端>/v1/register.go` 和 `internal/module`。采集任务放 `internal/task`。涉及凭据和监控数据时，沿用现有权限校验和敏感字段处理。

## Biz 根目录与 Case 拆分
- `backend/internal/biz` 下各业务模块根目录（如 `manager/admin`、`manager/app`）的业务代码只允许两类 Case。主 Case 与 Proto `XxxService` 一一对应，基础数据 Case 与单张表及其生成的 Repository 一一对应。`init.go` 只负责依赖注册。
- **一个 Case 只允许一个实现文件。** 修改前在当前 Go 包定位 `type XxxCase struct` 所在文件。构造函数、业务逻辑、专用辅助函数及所有以 `XxxCase` 或 `*XxxCase` 为接收者的公开、私有方法都写在该文件。
- 扩展已有 Case 时，禁止在同包另建文件或向历史拆分文件追加方法。修改散落在其他文件中的方法时，将该方法移回定义文件。交付前按接收者逐一核对本次新增或修改的方法。
- 例如 `ClusterInfoService` 对应的 `ClusterInfoCase` 统一写在所属端的 `cluster_info.go`。不能把该 Case 的方法拆到 `cluster_info_helper.go` 或 `cluster_info_validate.go`。
- 确需拆分时，按业务职责创建或复用子目录，将独立逻辑提取为 Go 子包中的函数或独立类型，由原 Case 调用。原 Case 的方法仍留在定义文件，禁止在根目录平铺辅助文件。
- 项目允许保留测试时，同一 Case 的测试只放在对应的 `<name>_test.go`，禁止按功能另建测试文件或在测试文件中给原 Case 增加方法。

## 数据库迁移脚本
- 修改迁移脚本前，必须读取 `backend/internal/const/app.go` 中的 `Version`，仅修改 `backend/migration/assets/v<Version>` 下的已有脚本。保留历史版本，禁止提前创建后续版本目录。
- 新增 SQL 必须按业务用途选择对应的原始脚本，按执行依赖顺序追加到文件末尾，先写被依赖的数据，再写引用它的数据。不得打乱已有语句顺序，不得新增迁移文件。
- 默认数据、配置更新和国际化译文分别追加到已有的 `default_data.up.sql`、`default_data_update.up.sql` 和各语言的 `i18n.<locale>.up.sql`，各语言的翻译目标和顺序必须一致。
- 通用迁移在 `mysql` 和 `postgres` 下均有对应脚本时，按各自方言同步追加，保持表结构、初始化数据、菜单权限、国际化内容和执行顺序一致。缺少对应脚本时不得自行补建文件。

## 生成与验证
- 从仓库根目录按需运行 `make -C backend gen`。在 `backend` 下执行 `go test ./...` 和 `go vet ./...`。需要真实数据库或集群的验证按本目录 README 准备独立测试环境，说明跳过的项目。
