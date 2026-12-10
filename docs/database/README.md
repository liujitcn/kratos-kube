# Kratos Kube 数据库设计

## 1. 设计范围

本设计覆盖 PC 原型的 24 个业务菜单及移动端对应页面。业务数据归属 kratos-admin 的租户及租户项目，集群是 Kubernetes 数据的采集、授权和查询单位。

建表设计采用 kratos-admin 当前默认数据库 MySQL 8.0。 业务表默认字符集为 `utf8mb4`，排序规则为 `utf8mb4_0900_ai_ci`。字段遵循底座的 `bigint` 主键、`smallint` 状态、时间、审计字段、毫秒软删除及索引命名约定。全部字段、注释、默认值及索引见 [schema.mysql.sql](schema.mysql.sql)。该文件用于设计评审和后续开发库建表及 GORM 生成。

### 枚举约定

枚举字段采用 `smallint`，注释使用底座代码生成器识别的 `字段名称：枚举【枚举名】` 格式。业务枚举及固定编号见 [enums.proto](enums.proto)，启用状态直接复用 kratos-core 的 `common.v1.Status`（1 启用、2 禁用）。各枚举的 0 为 Proto 未指定值，业务表使用明确的有效值。数据库 CHECK 约束及 API 层枚举校验共同保证数据一致性。

| 表名 | 字段 | 枚举 |
| --- | --- | --- |
| `cluster_credential` | `credential_type`、`status` | `ClusterCredentialType`、`Status` |
| `cluster_info` | `auth_type`、`status` | `ClusterAuthType`、`Status` |
| `cluster_status` | `connection_status`、`health_status` | `ConnectionStatus`、`HealthStatus` |
| `cluster_data_source` | `source_type`、`cluster_scope_type`、`connection_status`、`status` | `DataSourceType`、`DataSourceScopeType`、`ConnectionStatus`、`Status` |
| `resource_collection` | `scope_type`、`status` | `ResourceScopeType`、`ResourceCollectionStatus` |
| `resource_info` | `category`、`health_status` | `ResourceCategory`、`HealthStatus` |
| `resource_event` | `event_type` | `ResourceEventType` |
| `resource_change` | `change_type`、`change_category`、`health_status` | `ResourceChangeType`、`ResourceChangeCategory`、`HealthStatus` |
| `alert_rule` | `signal_type`、`severity`、`status` | `AlertSignalType`、`Severity`、`Status` |
| `alert_record` | `severity`、`status` | `Severity`、`AlertStatus` |
| `alert_action` | `action_type` | `AlertActionType` |
| `operation_record` | `target_type`、`status` | `OperationTargetType`、`OperationStatus` |
| `assessment_task` | `assessment_type`、`status` | `AssessmentType`、`AssessmentStatus` |
| `assessment_item` | `severity`、`result` | `Severity`、`AssessmentResult` |

集群环境编码 `environment` 可通过底座字典配置。Kubernetes 的 Group、Kind、API 版本、原因编码，以及运维动作 `action`、评估检查项编码和分类保留可扩展字符串。`active_key` 为告警活动周期唯一标记，取值为 1 或 NULL。


### 数据归属

| 数据 | 维护来源 | 平台存储方式 |
| --- | --- | --- |
| 集群、凭据、数据源、告警规则 | 平台管理端 | MySQL 业务表 |
| 资源对象、节点、命名空间、工作负载、CRD | Kubernetes API | kube-kit Informer 内存缓存及 MySQL 统一资源索引 |
| 关联关系、资源拓扑、实际 YAML、配置引用 | Kubernetes API、kube-kit | 按当前资源及 UID 即时读取、计算 |
| Kubernetes 原生事件和资源变更 | kube-kit 监听 | MySQL 历史记录 |
| CPU、内存、网络、历史时序 | Metrics API、Prometheus | 按集群、命名空间及时间范围查询，数据库保存数据源配置 |
| 容量、资源请求、限制及优化建议 | kube-kit、Metrics API、Prometheus | 实时计算，集群运行状态保存最近有效概况 |
| 容器日志 | Kubernetes 日志接口 | 按需读取当前容器及上一实例日志 |
| 平台应用 | 平台管理端、YAML 导入 | 应用定义、不可变版本、加密资源快照、部署实例及发布历史 |
| 外部应用、Helm、GitOps | Kubernetes API、Helm 历史及 GitOps 对象 | 实时读取、登记交付来源并保存脱敏版本资源快照 |
| 成本分析 | OpenCost | 数据源查询及范围汇总 |
| 证书有效期 | kube-kit `certificates` | 按需解析授权访问的证书，告警结果持久化 |
| 告警、人工诊断及升级评估 | 平台 | MySQL 业务表 |
| 站内消息以及发送、送达、阅读状态 | kratos-admin | 复用底座消息模块 |
| 用户、角色、租户、项目及菜单权限 | kratos-admin | 复用底座系统模块 |

## 2. 业务表清单

| 序号 | 表名 | 中文名称 | 职责 |
| ---: | --- | --- | --- |
| 1 | `cluster_credential` | 凭据 | 加密凭据及项目内授权引用 |
| 2 | `cluster_info` | 集群 | 纳管配置、环境、区域、连接参数、保留策略 |
| 3 | `cluster_status` | 集群状态 | 连接状态、版本、能力、健康状态、最新采集概况 |
| 4 | `cluster_data_source` | 数据源 | Prometheus、OpenCost 和各集群的数据源绑定 |
| 5 | `resource_collection` | 资源采集范围 | 已发现 API、采集范围、覆盖状态、版本及最近同步 |
| 6 | `resource_info` | 资源索引 | 多集群通用资源身份、健康状态及列表摘要 |
| 7 | `resource_event` | 原生事件 | Event 去重、出现次数、时间、关联资源 |
| 8 | `resource_change` | 资源变更 | 观测版本、变更路径及脱敏字段差异 |
| 9 | `alert_rule` | 告警规则 | 评估范围、条件、级别、持续时间及通知配置 |
| 10 | `alert_record` | 告警记录 | 告警生命周期、证据、确认信息及恢复时间 |
| 11 | `alert_action` | 告警处理 | 人工确认、取消确认和备注记录 |
| 12 | `operation_record` | 运维操作 | 操作对象、请求、执行状态、结果及底座审计关联 |
| 13 | `assessment_task` | 评估任务 | 升级评估及显式诊断任务、覆盖范围、版本及结果统计 |
| 14 | `assessment_item` | 评估明细 | 检查项、资源身份、结论及证据 |
| 15 | `cluster_service` | 应用 | 项目内可跨集群部署的应用定义与交付来源 |
| 16 | `cluster_service_version` | 应用版本 | 草稿、版本摘要、冻结时间及版本历史 |
| 17 | `cluster_service_config` | 版本资源 | 每个 Kubernetes 对象的独立加密清单及身份 |
| 18 | `cluster_service_deployment` | 部署实例 | 集群、命名空间、期望版本、确认版本及资源清单 |

### 关联关系

```mermaid
erDiagram
    BASE_TENANT ||--o{ BASE_TENANT_PROJECT : owns
    BASE_TENANT_PROJECT ||--o{ CLUSTER_INFO : manages
    BASE_TENANT_PROJECT ||--o{ CLUSTER_CREDENTIAL : owns
    BASE_TENANT_PROJECT ||--o{ ALERT_RULE : defines
    CLUSTER_CREDENTIAL o|--o{ CLUSTER_INFO : authenticates
    CLUSTER_CREDENTIAL o|--o{ CLUSTER_DATA_SOURCE : authenticates
    CLUSTER_INFO ||--o| CLUSTER_STATUS : tracks
    CLUSTER_INFO ||--o{ CLUSTER_DATA_SOURCE : connects
    CLUSTER_INFO ||--o{ RESOURCE_COLLECTION : discovers
    CLUSTER_INFO ||--o{ RESOURCE_INFO : observes
    CLUSTER_INFO ||--o{ RESOURCE_EVENT : stores
    CLUSTER_INFO ||--o{ RESOURCE_CHANGE : records
    RESOURCE_INFO o|--o{ RESOURCE_EVENT : relates
    RESOURCE_INFO ||--o{ RESOURCE_CHANGE : changes
    ALERT_RULE ||--o{ ALERT_RECORD : triggers
    CLUSTER_INFO ||--o{ ALERT_RECORD : belongs
    RESOURCE_INFO o|--o{ ALERT_RECORD : relates
    ALERT_RECORD ||--o{ ALERT_ACTION : handles
    BASE_TENANT_PROJECT ||--o{ CLUSTER_SERVICE : owns
    CLUSTER_SERVICE ||--o{ CLUSTER_SERVICE_VERSION : versions
    CLUSTER_SERVICE_VERSION ||--o{ CLUSTER_SERVICE_CONFIG : contains
    CLUSTER_SERVICE ||--o{ CLUSTER_SERVICE_DEPLOYMENT : deploys
    CLUSTER_INFO ||--o{ CLUSTER_SERVICE_DEPLOYMENT : targets
    CLUSTER_SERVICE_DEPLOYMENT ||--o{ OPERATION_RECORD : releases
    CLUSTER_INFO ||--o{ OPERATION_RECORD : executes
    BASE_OPERATION_LOG o|--o{ OPERATION_RECORD : audits
    CLUSTER_INFO ||--o{ ASSESSMENT_TASK : evaluates
    ASSESSMENT_TASK ||--o{ ASSESSMENT_ITEM : contains
    BASE_MESSAGE_TEMPLATE o|--o{ ALERT_RULE : notifies
```

关系均通过业务代码验证。历史表保留资源身份及操作时的上下文，支持资源、规则或集群退役后的历史查询。当前设计采用逻辑外键，避免资源索引归档触发历史级联删除。

## 3. 多集群资源模型

### 3.1 集群身份与授权

- 平台集群主键 `cluster.id` 作为 kube-kit `registry` 会话标识，Kubernetes 集群实际身份验证结果保存为 `cluster_uid`（可为空）。接入同一名称的不同实际集群时使用新的平台集群 ID。
- `tenant_id`、`project_id` 关联 `base_tenant`、`base_tenant_project`。集群及凭据的项目归属建立后保持稳定。其余数据表通过 `tenant_id`、`cluster_id` 关联对应集群及项目。
- 延用 `base_tenant_project_grant` 的项目授权与底座菜单权限。列表、详情、日志、指标、评估、导出及资源操作均限定为当前租户和已授权的集群 ID 集合。使用 Kubernetes API 时再检查对应资源及命名空间的有效授权。
- 凭据作为独立配置管理，由底座敏感字段加密设施或对应密钥服务提供加解密。凭据内容只有连接运行时可读取。配置、历史、审计、前端及日志使用脱敏信息。
- `InCluster` 指部署服务所在集群。Kubeconfig 使用配置指定的上下文。凭据更新时重新验证连接及实际集群身份，重新建立对应采集会话。

### 3.2 资源身份

| 用途 | 字段组合 |
| --- | --- |
| 平台资源索引ID | `resource.id` |
| Kubernetes 对象唯一实例 | `cluster_id + uid` |
| 业务资源逻辑名称 | `cluster_id + api_group + kind + namespace + name` |
| Kubernetes API 路由 | `api_group + api_version + api_resource + namespace + name` |
| 资源历史 | `cluster_id + resource_uid` 或 `resource_id` |

`kube-kit/resourceid` 的逻辑身份包含 Group、Kind、Namespace、Name。API 版本随 Discovery 转换，UID 保持对象实例身份。同名对象在不同集群、不同命名空间、不同资源类型中可以同时存在。同一逻辑资源删除后重建时使用新的 UID 和新的索引行。

命名空间级对象保存实际 namespace。Node、Namespace、PersistentVolume、CRD 等集群级对象使用空字符串。对于范围选择，`NULL` 或 `scope_type=2` 代表全部命名空间，具体取决于对应表的范围字段定义。前端的“全部集群”“全部命名空间”转换为授权范围查询条件。

### 3.3 统一资源索引

`resource_info` 是资源列表及健康状态的查询投影。数据来自 kube-kit `discovery`、`inventory`、`watch`、`health`、`resourceid`。`category` 按发现的 GroupKind 映射至 `ResourceCategory`。`health_status` 将 kube-kit 的 `Healthy`、`Progressing`、`Degraded`、`Unhealthy`、`Suspended`、`Missing`、`Unknown` 映射至 `HealthStatus` 中定义的数值。集群汇总健康状态使用同一枚举。

`summary` 为受控 JSON 对象，只保存列表所需信息。各类型的完整资源详情由 kube-kit 获取。

| 资源类型 | summary 建议字段 |
| --- | --- |
| Namespace | `phase`、`resource_count` |
| Node | `ready`、`schedulable`、`cpu_capacity_millicores`、`memory_capacity_bytes`、`pod_count`、`pod_capacity`、`conditions` |
| Deployment、StatefulSet、DaemonSet | `desired_replicas`、`ready_replicas`、`updated_replicas`、`restart_count`、`rollout_status` |
| Pod | `phase`、`node_name`、`ready_containers`、`container_count`、`restart_count` |
| Job、CronJob | `active`、`succeeded`、`failed`、`schedule`、`suspend`、`last_schedule_at` |
| Service、Ingress、Gateway、EndpointSlice | `service_type`、`ports`、`hosts`、`ready_endpoints` |
| PVC、PV、StorageClass | `phase`、`storage_class`、`capacity_bytes`、`access_modes` |
| ConfigMap、Secret | `type`、`key_count`，证书可保存必要的非敏感有效期元数据 |
| CRD、自定义资源 | `scope`、`served_versions`、`condition_summary` |

各类摘要按适用性选择字段。未知值省略或为 `null`。资源配置值、Secret 内容、容器环境变量及完整原始清单由授权的直接读取流程处理。

### 3.4 采集与一致性

1. 通过 Discovery 建立 `resource_collection`，按集群、GroupKind 和范围记录观测结果。每个范围独立维护 resourceVersion。
2. 首次完整 List 刷新资源索引，初次加载产生“首次观测”记录。正常 Informer 事件按 UID 更新索引，同时写入真实观测到的变更。
3. 被明确删除的资源标记 `removed_at`。完整 List 成功时可以协调缺失资源。采集失败、权限不足、监听间断及未覆盖范围保留上次观测值和不可用状态。
4. resourceVersion 作为不透明字符串进行相等比较和去重。资源投影、对应变更和已确认的采集版本保持事务一致性。
5. 集群总览按授权且可用的采集范围汇总。部分覆盖、断线、旧观测以及无数据的指标在接口中附带覆盖状态与观测时间。跨集群加权使用实际容量与用量。

## 4. 历史、告警及运维

### 4.1 Kubernetes 事件与资源变更

- `resource_event` 按 `(cluster_id, event_uid)` 唯一，协调 Core Event 和 events.k8s.io 的事件读取，更新原事件累计次数及首次、最后发生时间。原生事件类型 Normal、Warning 映射至 `ResourceEventType`，其他取值统一归为 OTHER。事件对象命名空间与关联资源命名空间分别保存。关联 UID 缺失时保留事件原始引用，匹配不上资源时 `resource_id` 为空。
- `resource_change` 按 `(cluster_id, resource_uid, resource_version, change_type)` 去重。`changed_fields` 保存 kube-kit 已有的变更字段路径，`field_diffs` 保存从监听前后对象计算的受控字段差异。
- 差异字段的 JSON 形态示例为 `[{"path":"spec.replicas","before":2,"after":3}]`。缺失、空值和无法获取前值由应用明确标记。kube-kit 当前时间线接口提供变更路径，完整差异值需要业务层补充生成。`change_category` 根据变更字段路径分类：单类字段映射为配置、状态、元数据或其他，多类字段映射为 MIXED，无字段分类时使用 NONE。
- 监听期间才能记录实际观测到的变化，重连缺口通过采集覆盖状态展示。变更时间表示观测时间。

### 4.2 告警

规则包含范围、信号类型、级别、评估间隔、持续时间、条件配置及通知策略。`condition_config` 约定包含 `version`、适用资源 GroupKind、标签筛选、结构化条件及阈值。规则监控资源、事件、指标或证书有效期。

`alert_record` 的指纹按规则、集群及所评估的稳定目标身份生成。目标可以是具体资源，也可以是集群或指标维度。`active_key=1` 表示未结束的告警周期，恢复或终止时置为 `NULL`，数据库唯一索引保证同一指纹最多存在一个活动周期。

| 告警状态 | 含义 |
| --- | --- |
| 等待触发 | 条件已满足，尚未达到持续时间 |
| 告警中 | 条件和持续时间满足，进入活动告警列表 |
| 已恢复 | 有有效观测证实条件不再满足 |
| 已终止 | 规则停用或目标明确退役，结束该周期 |

人工确认更新 `acknowledged_by`、`acknowledged_at` 并新增 `alert_action`。人工确认与条件恢复是独立状态。采集暂时不可用时保留告警及数据可用性信息。重新触发时创建新的告警周期并保留历史。

通知复用 `base_message_category`、`base_message_template`、`base_message`、`base_message_dispatch`、`base_message_delivery`。在底座消息管理中配置 `KUBE_ALERT`（告警消息）分类及模板，规则保存底座模板及接收主体配置，通过 `base_message.idempotency_key` 对告警 ID、通知阶段及接收策略去重。消息正文包含告警级别、集群、资源、触发原因和时间。PC、移动端共用站内信收件箱，阅读、归档、删除由底座消息投递记录管理。告警本身的生命周期由 `alert_record` 管理，监控页面查询告警记录。

### 4.3 运维操作及审计

`operation_record` 记录资源操作和应用交付请求的执行过程，保存集群、资源 UID、请求时的资源或交付版本、操作者、时间、状态及脱敏结果。操作幂等标识与请求摘要用于识别重复提交。访问底座 `base_operation_log` 的详细业务审计通过 `operation_log_id`、`request_id` 关联。应用及交付操作的结果同时在 Helm 或 GitOps 对象上读取。

对执行结果未知的记录，应用根据实际集群状态核对结果。资源操作应校验当前授权和对象版本。需要异步处理的较长操作使用底座已授权的任务运行机制，操作记录负责业务结果关联。

### 4.4 评估与诊断

`assessment_task` 统一保存显式执行的升级评估和资源诊断任务。升级评估记录实际集群版本、目标版本及评估规则版本。诊断任务保存目标的 UID 和名称。

`assessment_item` 每行对应一个检查项和一个检查目标，保存通过、关注、失败、未知、不适用结果及脱敏证据。任务的 `coverage` 区分成功读取、无权限或未接入的检查依赖。异常资源中心直接从当前索引及诊断计算结果聚合，显式任务用于回看评估结论。

### 4.5 应用版本和交付实例

平台应用可先建立定义，也可从多文档 YAML 或 Kubernetes List 同时创建应用和初始草稿。清单按 Group、Kind、Name 拆分为独立资源快照，版本发布后冻结。一个版本可投放至多个授权集群及命名空间。配置表加密存储整个声明式资源对象，Secret 的接口展示隐藏内容。

部署实例保存期望版本、已确认版本以及历史资源清单，操作记录关联本次部署及版本。执行前逐资源 dry-run，发布时校验目标集群身份、资源 UID、资源版本及部署归属。仅在所有资源操作被 API 确认后推进已确认版本。运行健康、Pod 状态、日志与拓扑通过资源采集和实时查询获取。

已发现的 Helm、GitOps 和普通资源可登记来源。Helm 发布快照包含脱敏后的 Manifest 对象列表及来源记录，普通资源和 GitOps 保存脱敏观测投影。外部快照用于版本观测与关联，交付继续由原来源负责。

## 5. 原型页面映射

| 原型页面 | 使用的业务表 | 主要实时能力 |
| --- | --- | --- |
| 运维总览 | `cluster_info`、`cluster_status`、`resource_info`、`alert_record`、`resource_change` | metrics、observability |
| 异常资源 | `resource_info`、`resource_collection`、`resource_event`、`alert_record`、`assessment_task`、`assessment_item` | health、diagnostics、resourcecontext |
| 集群列表及详情 | `cluster_info`、`cluster_credential`、`cluster_status`、`cluster_data_source`、`resource_collection` | client、registry、discovery |
| 命名空间 | `resource_info`（Namespace） | resource、inventory |
| 节点管理 | `resource_info`（Node） | health、metrics、workload、scheduling |
| 工作负载 | `resource_info`、`operation_record` | workload、rollout、container、logs |
| 网络资源 | `resource_info`、`operation_record` | serving、relations、resource |
| 存储资源 | `resource_info`、`operation_record` | storage、resource |
| 配置资源 | `resource_info`、`operation_record` | configrefs、resource |
| 自定义资源 | `resource_collection`、`resource_info` | discovery、ecosystem、resource |
| 资源拓扑 | `resource_info` | topology、relations、ownership |
| 资源对比 | `resource_info` | resource、timeline |
| 应用管理 | `resource_info`、`operation_record` | applications、ownership |
| Helm 管理 | `cluster_info`、`operation_record` | helm、manifest |
| GitOps 管理 | `resource_info`、`operation_record` | gitops、relations |
| 资源监控 | `cluster_status`、`cluster_data_source`、`resource_info` | metrics、performance |
| 容量分析 | `cluster_status`、`resource_info`、`cluster_data_source` | metrics、scheduling、rightsizing |
| 成本分析 | `cluster_data_source`、`cluster_info` | cost |
| 事件中心 | `resource_event`、`resource_info` | events |
| 告警中心 | `alert_rule`、`alert_record`、`alert_action` | health、metrics、events、certificates |
| 变更时间线 | `resource_change`、`resource_event` | watch、timeline |
| 证书管理 | `resource_info`、`alert_record` | certificates |
| 升级评估 | `assessment_task`、`assessment_item` | upgrade、inventory |
| 操作审计 | `operation_record`、`base_operation_log` | 底座操作审计 |

资源详情按资源 ID 与 UID 动态关联 Pod、状态条件、事件、历史、诊断及当前清单。移动端查询同一业务模型和授权范围。

## 6. 数据保留及实施顺序

- 集群、凭据、数据源及规则按底座毫秒软删除机制管理。禁用后停止对应采集与评估，并妥善收敛相关告警周期。
- 事件和变更记录默认保留 30 天，按集群配置通过时间索引分批归档或清理。资源索引保留当前资源及必要的已删除资源引用，历史表内保存独立的身份字段。
- 告警、处理记录、操作审计、诊断和升级评估通过底座归档及保留策略统一管理，按业务记录之间的关联顺序归档。
- 首期实现顺序为集群和凭据、采集覆盖及资源索引、事件和变更、告警、数据源和监控、交付及评估。
- 正式开发时先在独立开发库建立结构，通过项目生成链路生成 GORM 数据模型及查询代码。未来服务启动迁移遵循 kratos-admin 的 AutoMigrate 及 `v0.0.1` 初始化数据约定。
