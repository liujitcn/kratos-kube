# 项目开发规则

## 数据库迁移脚本
- 修改迁移脚本前，必须读取 `backend/internal/const/app.go` 中的 `Version`，仅修改 `backend/migration/assets/v<Version>` 下的已有脚本。保留历史版本，禁止提前创建后续版本目录。
- 新增 SQL 必须按业务用途选择对应的原始脚本，按执行依赖顺序追加到文件末尾，先写被依赖的数据，再写引用它的数据。不得打乱已有语句顺序，不得新增迁移文件。
- 默认数据、配置更新和国际化译文分别追加到已有的 `default_data.up.sql`、`default_data_update.up.sql` 和各语言的 `i18n.<locale>.up.sql`，各语言的翻译目标和顺序必须一致。
- 通用迁移在 `mysql` 和 `postgres` 下均有对应脚本时，按各自方言同步追加，保持表结构、初始化数据、菜单权限、国际化内容和执行顺序一致。缺少对应脚本时不得自行补建文件。
