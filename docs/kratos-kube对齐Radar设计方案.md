# kratos-kube 对齐 Radar 并补齐智能排障短板 —— 修订设计方案

| 项 | 内容 |
| --- | --- |
| 文档版本 | v2.0（修订评审稿） |
| 日期 | 2026-12-17 |
| 状态 | 待评审 |
| 目标读者 | 后端 / 前端 / 测试 / 运维 / 产品 |
| 基线 | kratos-admin backend v0.1.34、kratos-core v0.0.58、kube-kit v0.0.3 |
| 参考对象 | skyhook-io/radar v1.24.0、kubernetes-sigs/headlamp v0.46.0 |

> 本方案以当前仓库源码、配置和生成链路为现状依据，以 `skyhook-io/radar` 的实时状态、Issues、Topology、Timeline、MCP 和 AI investigation 能力为对齐参照。
>
> Radar 不是简单的“watch + SSE + MCP + Issues 表”。本方案将“实时采集、规范化状态、事件与变更、诊断发现、证据包、领域 API、UI/MCP/SSE/Agent 复用”作为一个整体设计。
>
> 本文是设计材料，不是执行指令。未在本文中明确冻结的实现细节，应在对应里程碑开始前通过评审和验证确定。

---

## 1. 目标、范围与非目标

### 1.1 北极星目标

在不破坏现有多租户、权限、告警、应用发布和移动端能力的前提下，让 kratos-kube 具备 Radar 式的智能排障体验：

- 状态足够新鲜：关键资源变化可以在可观测延迟内到达平台和前端；
- 结果可归因：诊断结果能关联资源、事件、变更、告警和评估证据；
- 结果可消费：同一份领域数据可以被管理端、移动端、MCP 和外部 Agent 使用；
- 结果可解释：明确证据来源、采集时间、覆盖范围、权限隐藏和不确定性；
- 交付可灰度：实时采集、MCP、Issue 和高级数据源都可以独立启停和回滚。

### 1.2 第一阶段目标

第一阶段只承诺完成一条可验证的只读排障闭环，不承诺一次覆盖所有 Radar 能力：

```text
Kubernetes watch / 轮询兜底
  → 规范化资源状态、事件和变更
  → 诊断检测器与 Issue 投影
  → 统一领域服务
  → 管理端查询 / SSE / 只读 MCP / 证据包
```

| 编号 | 目标 | 验收口径 |
| --- | --- | --- |
| G1 | 建立 AI/MCP 领域语义层 | 首期提供经过权限和脱敏验证的只读领域工具；工具返回统一结构化证据，不以 CRUD 工具数量作为唯一指标 |
| G2 | 缩短状态新鲜度 | 对已开启实时采集的关键资源，分别测量 API Server → collector → 持久化 → SSE → 前端的分段延迟，整体 P95 目标不超过 5 秒；未开启实时采集时保持轮询行为 |
| G3 | 提供可解释的故障队列 | Issue 具备稳定指纹、生命周期、严重度、证据引用、覆盖范围和历史 occurrence，可按严重度和新鲜度排序 |
| G4 | 提供基础拓扑和关联下钻 | 首期支持 OwnerReference、Service selector、Ingress backend 等结构关系，并能从异常节点下钻到资源和证据 |
| G5 | 保持平台优势 | 多租户隔离、RBAC、Secret 脱敏、现有应用发布、告警、移动端和四语能力不退化 |

### 1.3 范围分层

#### 首期范围（P0/P1）

- 资源状态、事件、变更的统一领域模型；
- 现有 watch 能力的长期化、断线恢复和轮询兜底；
- 业务事件发布和权限感知的 SSE 订阅；
- 只读 MCP 领域工具；
- Issue 当前投影、occurrence 历史、证据引用和基础排序；
- 基础结构拓扑；
- 资源或 Issue 范围内的调查证据包。

#### 后续范围（P2）

- Hubble / Istio / Calico / Beyla 等服务流量数据源；
- Trivy 等漏洞数据源；
- Helm/GitOps 期望状态、观测状态和漂移时间线；
- 基于已有领域数据的外部 Agent CLI 调查。

#### 独立评估范围（P3）

- Web Terminal；
- 单二进制或 kubectl plugin 本地形态。

这两项不作为首期智能排障闭环的前置条件，也不与首期实时采集和 Issue 计划绑定排期。

### 1.4 非目标

- 不替换 kratos-admin 底座的账号、租户、权限、调度和消息队列体系；
- 不将 kratos-kube 改造成 Radar 的单二进制部署形态；
- 不实现 Headlamp 式第三方插件市场；
- 不建设通用 APM、日志检索或通用数据湖；
- 不在首期实现 AI 自动修复闭环；写操作必须经过独立权限、预检、审计和人工确认；
- 不把“复制 prompt”描述为“平台已经完成 AI 诊断”；
- 不为了对齐 Radar 而删除 kratos-kube 已有的多租户、告警、发布和移动端能力。

---

## 2. 当前现状与差距分析

### 2.1 功能维度

| 功能域 | kratos-kube 当前状态 | 对齐目标 | 差距定性 |
| --- | --- | --- | --- |
| 健康诊断 / Issues | 已有 `kube-kit/diagnostics`、`assessment_item`、`alert_record` 和升级评估，但没有统一的可排序故障投影 | Ranked Issues、证据下钻、历史 occurrence 和资源级调查 | P0/P1 |
| AI / MCP | 底座 MCP 已配置，业务 `RegisterMCP` 仍为空；已有生成的 MCP 工具代码，不能直接视为业务工具已完成 | 只读领域工具、统一证据契约、可选外部 Agent 调查 | P0 |
| 实时性 | `manager.kube.Monitor` 仍由约两分钟 cron 驱动；同时已经存在任务级资源 watch，但不是长期共享 informer/cache，也没有业务 SSE 生产者 | 长期 collector、断线恢复、资源版本重同步、权限感知 SSE | P0 |
| 拓扑 | `topology` 页基于 `related_uid` 做列表式关联 | 有向结构边、覆盖范围和节点下钻 | P1 |
| 服务流量 | 当前未形成统一流量边模型 | 可选数据源、时间窗口流量边、错误率和覆盖范围 | P2 |
| 漏洞扫描 | 当前未形成统一漏洞结果模型 | 可选 Trivy 数据源和漏洞视图 | P2 |
| Helm / GitOps | 已有交付资源投影、版本 diff、预检和发布能力 | 期望/观测/来源三方对比、漂移时间线 | P2 |
| Web Terminal | 当前没有 | 独立安全评审后再做 | P3 |
| 本地优先形态 | 当前为 C/S 部署 | 独立产品形态评估，不影响主链路 | P3 |
| 资源浏览、多租户、告警、审计、应用发布、移动端 | 是 kratos-kube 的现有优势 | 对齐 Radar 时必须保持 | 保护项 |

结论：主要差距是“实时状态 + 可解释诊断 + AI 可消费的领域语义”，不是继续增加资源 CRUD 页面。

### 2.2 架构维度

| 维度 | kratos-kube 当前状态 | Radar 对齐启示 | 设计结论 |
| --- | --- | --- | --- |
| 部署形态 | Vue3 + Go + MySQL + Redis 的企业多租户平台 | Radar 的本地优先不是本项目必须复制的形态 | 保留现有平台形态，复用企业能力 |
| 采集方式 | 定时全量采集，并已有任务生命周期内的资源 watch | Radar 强调长期实时状态和共享数据模型 | 将现有 watch 改造成受控的长期 collector，不从零假设没有 watch |
| 数据模型 | 有 `resource_info`、`resource_event`、`resource_change`、告警和评估表 | 需要把状态、事件、变更、Issue、证据和关系串起来 | 增加规范化关联，不把所有内容塞进 JSON |
| 实时通道 | 底座已提供 `/events`，业务生产者和订阅协议尚未闭环 | 实时事件是 UI、MCP 和调查的共同基础 | 复用现有 SSE，先定义业务 stream 和授权过滤 |
| AI 接口 | 现有 RPC 偏 CRUD，业务 MCP 尚未注册 | AI 需要有边界、可解释、可脱敏的领域工具 | MCP 与 RPC 共享领域 Case，不让 UI 自调用自身 MCP |
| 扩展数据源 | 已有 `cluster_data_source` 等扩展基础 | Radar 可组合多类集成数据源 | 每个数据源必须声明 freshness、coverage 和权限边界 |

### 2.3 已确认的仓库事实

- `backend/internal/task/monitor.go` 已在全量采集后启动资源 watch；
- `backend/internal/task/resource_watch.go` 已存在资源集合 watch、事件消费、资源版本校验和断线处理；
- 当前 watch 仍受 Monitor 任务生命周期和超时约束，不等同于长期共享 informer/cache；
- `backend/internal/server/manager/admin/v1/register.go` 和 `backend/internal/server/manager/app/v1/register.go` 中的 `RegisterMCP` 当前为空；
- 生成目录中已经存在 MCP tool 代码，工具是否注册、是否只读、是否经过领域权限过滤需要单独确认；
- `backend/configs/server.yaml` 已配置 `server.mcp.path: /mcp` 和 `server.sse.path: /events`，但不能据此推断底座已经支持任意 `readonly_path` 或双 catalog 配置；
- 当前拓扑页面已经存在，首期工作是升级关系模型和交互，不是从零创建拓扑入口；
- 现有 `resource_change` 已具备 `field_diffs`、变更分类和资源版本等时间线基础。

---

## 3. 设计原则与待决策事项

### 3.1 设计原则

1. **先统一事实，再扩展功能**：Issue、拓扑和 AI 都依赖统一的资源、事件、变更和证据契约。
2. **领域服务是唯一业务入口**：RPC、MCP、SSE 和前端不直接绕过 Case 访问 data 层。
3. **实时链路可降级**：watch 不是唯一事实来源，resource version 过期、Redis 故障或 collector 失联时必须能全量重同步或回退轮询。
4. **Issue 不是普通待办事项**：检测生命周期与用户确认、静默、抑制分离建模。
5. **证据优先于结论**：不能提供完整证据时，返回 `unknown`、`incomplete` 或 `rbac_withheld`，不能伪装成确定结论。
6. **只读优先**：首期只注册查询、诊断和关系工具；写工具单独评审、单独权限、单独审计。
7. **默认关闭和按集群灰度**：实时采集、高级数据源和高风险能力都必须可以独立关闭。

### 3.2 待决策事项

| 编号 | 事项 | 默认建议 | 进入开发前的验证 |
| --- | --- | --- | --- |
| D1 | MCP 是否支持独立只读/可写 endpoint | 首期使用一个只读 catalog；只有 transport 明确支持时再拆双 endpoint | 阅读并测试实际 transport/config 结构，不凭 YAML 字段名假设能力 |
| D2 | collector 的部署与所有权 | 每个启用实时采集的 cluster 同时只能有一个 active collector，使用 lease/leader 机制 | 多实例部署和故障接管测试 |
| D3 | Redis Stream 的职责 | 作为跨实例异步传播和积压缓冲，不作为唯一事实源；MySQL 投影和 Kubernetes resync 可重建事实 | 明确 consumer group、ack、retry、DLQ、保留期和降级行为 |
| D4 | 首期支持的关键资源 | 先选择 Pod、Deployment、ReplicaSet、Service、Ingress、Event 等有限集合 | 根据集群规模和关键故障场景建立 golden cases |
| D5 | 外部 Agent 接入方式 | 首期只产出 Investigation Context；Agent CLI 接入作为后续适配器 | 明确输入证据、输出格式、失败和超时状态 |
| D6 | 高级数据源可用性 | Traffic、Vulnerability、GitOps 均按可选数据源设计 | 盘点 `cluster_data_source` 和目标集群实际安装情况 |

---

## 4. 总体架构

```text
Kubernetes API
    │
    ├─ watch / bookmark / delete
    └─ list 全量重同步
    │
    ▼
Collector
    ├─ cluster lease / ownership
    ├─ resourceVersion checkpoint
    ├─ 去重、合并、限流、断线恢复
    └─ watch 失败时触发 resync 或轮询兜底
    │
    ▼
Canonical Resource Layer
    ├─ resource_info 当前状态
    ├─ resource_event 事件时间线
    ├─ resource_change 变更 diff
    └─ resource_relation / edge 关系投影
    │
    ▼
Detector / Reconciler
    ├─ 规则诊断、告警、评估结果归一化
    ├─ Issue 当前投影
    ├─ Issue occurrence 历史
    └─ Evidence reference
    │
    ▼
Domain Case / Query Layer
    ├─ Admin/App RPC
    ├─ read-only MCP
    ├─ 权限感知 SSE
    └─ Investigation Context / Agent adapter
```

关键约束：

- UI 不通过 HTTP 调用自己的 MCP endpoint；UI 和 MCP 共享同一套领域 Case；
- SSE 推送的是规范化业务事件，不直接把 Kubernetes 原始 watch payload 全量暴露给前端；
- Redis Stream 用于异步传播、积压和跨实例协调，不能取代资源版本和全量重同步；
- 任何查询结果都必须经过租户、项目、集群和资源权限过滤；
- 任何 evidence 都必须经过脱敏策略，并带有来源和覆盖信息。

---

## 5. 统一领域契约

### 5.1 资源、事件与变更

资源状态、事件和变更分别表达不同事实：

- `resource_info`：某资源当前可见状态的投影；
- `resource_event`：Kubernetes Event 或平台观测事件；
- `resource_change`：两个资源版本之间的字段差异；
- `resource_edge`：资源之间的结构关系；
- `traffic_edge_snapshot`：指定时间窗口内的流量关系。

事件至少包含：

```text
cluster_id
resource_uid
api_group / api_version / kind
namespace / name
event_type: ADDED / MODIFIED / DELETED / BOOKMARK / RESYNC
resource_version
observed_at
source
coverage
```

`DELETED`、`BOOKMARK`、`RESYNC` 和 resource version 过期不能被当作普通 `MODIFIED` 处理。

### 5.2 Issue 模型

Issue 是诊断检测器输出的当前发现，不是资源事件的简单镜像，也不是用户待办事项。

建议至少拆分为以下概念：

#### `kube_issue`：当前 Issue 投影

```text
id
tenant_id
project_id
cluster_id
resource_uid
api_group
kind
namespace
name
category
code
severity
lifecycle_status       # active / recovered / unknown
handling_status        # open / acknowledged / suppressed
fingerprint
detector_version
first_observed_at
last_observed_at
last_recovered_at
occurrence_count
latest_summary
latest_evidence_id
created_at
updated_at
```

#### `kube_issue_occurrence`：Issue 出现和恢复历史

用于记录一次 Issue 的出现、持续、恢复和重新出现，资源被删除并重新创建时通过新的 UID 或 fingerprint 形成新的 occurrence。

#### `kube_issue_evidence`：Issue 与证据的关联

不把完整证据全部嵌在 `evidence_json` 中，而是保存证据类型、来源引用、摘要和观测时间，详细内容复用资源事件、资源变更、告警和评估记录。

#### `kube_issue_ack`：用户处置记录

用于 acknowledged、snoozed、suppressed 等人工状态，包含操作者、原因、开始时间和结束时间。

Issue 指纹必须至少区分 tenant、project、cluster、资源 UID、资源类型、诊断类别和归一化原因。不能只用资源名称或错误码去重。

### 5.3 Evidence 契约

所有 RPC、MCP 和 Investigation Context 共享以下语义：

```json
{
  "type": "resource_event",
  "source": "kubernetes_event",
  "source_ref": "event-id-or-resource-change-id",
  "observed_at": "2026-12-17T10:00:00Z",
  "resource_version": "12345",
  "freshness": "fresh",
  "confidence": "high",
  "coverage": {
    "complete": true,
    "limited_by": ""
  },
  "rbac_withheld": false,
  "truncated": false,
  "summary": "容器连续重启"
}
```

必须支持以下状态：

- `complete=false`：采集范围或数据源不完整；
- `rbac_withheld=true`：用户无权查看部分资源或字段；
- `truncated=true`：因数量、时间或预算限制被截断；
- `unknown`：当前证据不足以判断，而不是判定为正常；
- `stale`：数据超过 freshness 窗口。

### 5.4 拓扑契约

结构边和流量边分开建模。

#### `resource_edge`

```text
tenant_id
project_id
cluster_id
from_uid
to_uid
relation_type
source                  # owner_reference / selector / ingress / gitops / helm
confidence
observed_at
valid_from
valid_to
```

首期实现：

1. OwnerReference；
2. Service selector → Pod；
3. Ingress backend → Service。

GitOps、Helm 和其他来源后续接入，必须保留来源和置信度。

#### `traffic_edge_snapshot`

按时间窗口保存调用量、错误率、延迟等流量指标，不与结构边共用同一套生命周期。

拓扑 API 返回：

```text
nodes
edges
coverage
generated_at
```

不能只返回一组没有权限和完整性说明的 UID 边。

### 5.5 Investigation Context

首期平台输出的是有边界的调查证据包，范围由以下条件共同控制：

```text
target: issue / resource / cluster
time_window
resource_kinds
max_items
max_bytes
```

输出包括：

- 目标资源和关联资源；
- 当前状态、事件和变更；
- Issue 和诊断规则；
- evidence 引用和覆盖范围；
- 明确的 unknown、incomplete 和权限隐藏项；
- 可选的 Markdown/prompt 导出。

平台只有在接入外部 Agent 并获得其输出后，才能称为 AI 调查结论。Agent 结论必须引用平台 evidence，不允许把无证据的自然语言推断写回 Issue。

---

## 6. 分项设计

### S0 · 契约和运行时前置（P0，M0）

在实现具体页面和工具前完成：

1. 确认 MCP transport 是否支持工具 catalog、只读/写隔离和多 endpoint；
2. 确认 collector 的部署位置、租约和故障接管机制；
3. 冻结 Issue、Evidence、Timeline、Topology 和 Investigation Context 契约；
4. 选择首期关键资源和 golden cases；
5. 盘点目标集群规模、API Server 限制以及可用数据源；
6. 确认新增表、索引、保留期和迁移策略。

S0 未通过前，不进入 S1-S5 的大规模并行开发。

### S1 · 只读 MCP 领域工具（P0，M1）

**当前事实**：底座已经配置 `/mcp`，但业务 `RegisterMCP` 为空。生成的 MCP 工具代码不代表已经形成安全的领域工具目录。

#### 工具分层

首期只注册以下只读领域工具：

- `get_cluster_overview`
- `list_issues`
- `get_issue_context`
- `get_resource`
- `get_events`
- `get_changes`
- `get_related_resources`
- `get_investigation_context`

已有资源查询能力可以继续提供原子工具，但必须统一权限、分页、数量上限、脱敏和 coverage 语义。不要为了达到“12 个工具”而暴露大量生成的 CRUD 工具。

#### 诊断粒度

不把 `diagnose_cluster` 作为首期主工具。若保留集群级入口，也只能作为有预算和范围限制的编排工具，必须指定：

- namespace 或资源范围；
- time window；
- resource kinds；
- max items / max bytes；
- evidence completeness。

首选调用链是：

```text
list_issues
  → get_issue_context
  → get_related_resources
  → get_events / get_changes
  → get_investigation_context
```

#### 注册与权限

- 默认只读；
- 写工具不与只读 catalog 混合；
- 若底座不支持双 endpoint，使用单 endpoint + 工具目录和权限过滤；
- 参数校验、租户项目范围、资源权限和脱敏必须在领域服务层和 MCP 适配层共同保证；
- 工具返回结构化 JSON，Markdown 由前端或 Agent 渲染；
- 所有列表工具必须有分页和上限，所有诊断工具必须有预算。

#### 模块边界

- `internal/biz/manager/admin/ai_diagnose.go`：领域编排 Case；
- `internal/server/manager/admin/v1/mcp_tools.go`：MCP 参数和协议适配；
- `internal/server/manager/app/v1/mcp_tools.go`：移动端允许暴露的只读工具，不能直接复制管理端权限；
- 具体工具复用既有资源、告警、评估和变更 Case，不直接访问 data 层。

#### 验收标准

- 标准 MCP client 可以枚举首期只读工具；
- 跨租户、跨项目和无权限资源调用均被拒绝；
- Secret 和敏感 ConfigMap 字段不会出现在输出、错误和 evidence 摘要中；
- 超过数量或字节预算时返回 `truncated=true`；
- 数据不足时返回 `unknown` 或 `incomplete`，不伪造正常结论。

### S2 · 长期 collector、变更时间线与 SSE（P0，M1→M2）

**当前事实**：仓库已经有 `monitor.go` 和 `resource_watch.go`，因此本项是“改造和补全”，不是从零新增 watch。

#### 采集流程

```text
现有任务启动 / collector 接管
  → list 初始快照
  → 保存 resourceVersion checkpoint
  → watch ADDED/MODIFIED/DELETED/BOOKMARK
  → 按 resource UID 去重和合并
  → 幂等更新当前状态和 change/event
  → 触发 detector / issue reconciler
  → 发布权限感知的业务 SSE 事件
```

#### 必须补齐的能力

1. **collector ownership**：一个 cluster 同时只能有一个 active collector，使用 lease、leader election 或等价机制；
2. **断线恢复**：watch 断线后按 checkpoint 续接，resource version 过期时执行 list 全量重同步；
3. **任务解耦**：不能让 Monitor 的短生命周期直接决定实时数据是否存在；
4. **事件分类**：区分状态事件、变更事件、删除、bookmark、resync 和 unknown；
5. **批处理与背压**：按资源 UID 合并，控制 MySQL 写入和 SSE 广播频率；
6. **轮询兜底**：watch 关闭、Redis 不可用或 collector 异常时，维持可用的轮询路径；
7. **可观测性**：记录连接数、watch 延迟、resource version、积压、重同步次数、丢弃和降级原因。

#### Redis Stream 约束

Redis Stream 只作为跨实例异步传播和积压缓冲，不作为唯一事实源。必须明确：

- consumer group、ack、retry 和 dead-letter；
- 事件幂等 key；
- 事件保留时间和积压告警；
- Redis 不可用时的降级行为；
- 数据库和 Kubernetes API 是否可以独立重建当前投影。

#### SSE 约束

复用现有 Core SSE 能力，新增业务 stream 和事件类型，不直接裸推原始 Kubernetes payload。每次订阅必须绑定：

- tenant/project/cluster 范围；
- 当前用户的资源权限；
- 事件类型和资源类型过滤；
- 断线重连后的权限重新校验；
- 是否支持事件重放以及重放窗口。

#### 验收标准

- 已开启实时采集的关键资源，在分段延迟指标中达到 P95 目标；
- watch 断线、resource version 过期和 collector 故障后可以自动重同步；
- 多实例不会为同一 cluster 产生重复 active collector；
- 同一资源的短时间事件可以合并，事件风暴不导致前端和数据库失控；
- 关闭实时开关后可以回到轮询，现有业务行为不被破坏。

### S3 · Ranked Issues 故障队列（P1，M2）

**现状**：诊断、告警和评估结果分散在不同表中，缺少统一的当前 Issue 投影和历史 occurrence。

#### 改进方案

1. 按第 5.2 节建立 `kube_issue`、`kube_issue_occurrence`、`kube_issue_evidence` 和 `kube_issue_ack`；
2. 由 Detector/Reconciler 统一计算，不让每个 watch 事件直接插入一个 Issue；
3. 复用 `assessment_item`、`alert_record`、`resource_event` 和 `resource_change` 作为证据来源；
4. 使用稳定 fingerprint 去重，并区分 recovered、unknown、acknowledged 和 suppressed；
5. 首期只支持有限的高价值诊断规则，优先 CrashLoop、ImagePullBackOff、节点版本不一致、资源异常和关键事件冲突；
6. 提供 `PageIssue`、`GetIssue`、`GetIssueContext`，用户处置接口单独设计并审计。

#### 前端

增加 Issues 页面，但页面应表现为诊断结果队列，而不是普通任务看板。至少支持：

- 严重度、最近观测时间和影响资源排序；
- active/recovered/unknown 和用户处置状态过滤；
- 下钻到证据、资源、事件、变更和拓扑邻居；
- 明确展示证据不完整、权限隐藏和数据过期。

#### 验收标准

- golden cases 能稳定产生预期 Issue；
- 同一故障不会因 watch 事件重复产生多个当前 Issue；
- 恢复和重新出现可以形成正确 occurrence；
- 每个 Issue 的结论都能追溯到至少一个 evidence reference；
- 跨租户和无权限下钻均被拒绝。

### S4 · 基础结构拓扑（P1，M2）

**现状**：当前 `topology` 页面依赖 `related_uid` 列表式关联，首期应升级数据模型和交互，不重复创建新的入口。

#### 改进方案

1. 新增 `resource_edge`，字段至少包含租户、项目、集群、两端资源标识、关系类型、来源、置信度和观测时间；
2. 首期实现 OwnerReference、Service selector、Ingress backend；
3. 返回 `nodes + edges + coverage + generated_at`；
4. 前端复用 `ResourceDetail`，支持节点点击、Issue 标记、局部展开和权限隐藏提示；
5. `related_uid` 只作为兼容或回填来源，不能继续承担全部关系语义。

#### 验收标准

- 给定 Deployment，可以在一跳范围内看到 ReplicaSet/Pod 等 OwnerReference 关系；
- 给定 Service，可以看到 selector 推导出的 Pod，且显示关系来源；
- 给定 Ingress，可以看到 backend Service；
- 数据不完整或无权限时显示 coverage，不把缺失误报成不存在；
- 节点可以下钻到现有资源详情和 Issue 上下文。

### S5 · Investigation Context 与外部 Agent（P1，M2→M3）

**第一阶段**：前端提供“生成调查证据包”，调用领域 Case，而不是调用自身 MCP。证据包可以导出 JSON、Markdown 或 prompt。

**第二阶段**：接入 Claude Code、Codex、Cursor 等外部 Agent CLI 适配器，建立 investigation run，记录：

- 输入证据范围和版本；
- Agent 调用状态、超时和错误；
- Agent 输出；
- 输出中的 evidence 引用；
- 人工确认或驳回结果。

#### 验收标准

- 点选 Issue 或资源后可以生成有边界的 Investigation Context；
- 证据包包含来源、时间、覆盖和权限隐藏信息；
- 证据包过大时有明确截断提示；
- 未接入 Agent 时，页面明确显示“证据包已生成”，不宣称“AI 已完成诊断”；
- 接入 Agent 后，结论必须能够引用平台 evidence。

### S6 · 服务流量 Traffic（P2）

通过 `cluster_data_source` 接入 Hubble、Istio、Calico 或 Beyla 等数据源，单独写入 `traffic_edge_snapshot`。不能将流量边简单作为 `resource_edge.relation_type=traffic` 的普通结构边。

必须包含：

- 时间窗口；
- 请求量、错误率、延迟等指标；
- 数据源和 freshness；
- 无数据源、数据过期和采集失败状态。

### S7 · 漏洞扫描（P2）

按可选 Trivy 数据源设计漏洞结果模型，至少区分：

- 镜像、工作负载和命名空间；
- 漏洞严重度和修复版本；
- 扫描时间和扫描器版本；
- 结果过期、部分扫描和无权限状态。

### S8 · Helm/GitOps 深度（P2）

复用现有版本 diff、预检和发布能力，增加：

- 来源版本；
- 期望版本；
- 集群观测版本；
- 漂移发现时间；
- 与相关 Issue 和资源变更的关联。

优先实现只读漂移和历史时间线，修复建议仍需经过人工确认，不直接执行变更。

### S9 · Web Terminal（P3，独立安全评审）

Web Terminal 不属于首期排障闭环。若后续实施，必须单独完成：

- apiserver `exec` 子资源代理方案；
- RBAC 和集群级开关；
- 命令、会话、操作者和目标资源审计；
- 连接超时、并发和资源限制；
- 禁止把“只读 shell”当作可靠安全边界；
- 默认关闭和紧急关闭开关。

### S10 · 本地优先形态（P3，独立产品评估）

本地二进制或 kubectl plugin 可以复用 kube-kit，但应单独定义：

- 本地凭证和权限边界；
- SQLite 投影和数据保留；
- 与服务器 Issue/evidence 模型的兼容策略；
- 离线状态和重连同步；
- 独立构建、发布和支持范围。

在这些问题明确前，不把 S10 纳入主链路排期。

---

## 7. 实施里程碑与退出条件

本方案不为尚未验证的人力和集群规模预设固定周数。每个里程碑应在退出条件满足后再进入下一阶段。

| 里程碑 | 交付内容 | 退出条件 |
| --- | --- | --- |
| M0 · 契约和前置 | S0；事实核对；MCP transport 验证；collector ownership、Issue、Evidence、Topology 契约冻结；golden cases 和压测环境 | D1-D6 已转为明确决策；关键资源、保留期、权限矩阵和回滚开关已确认 |
| M1 · 只读实时闭环 | S1 只读 MCP；S2 单集群或小规模集群 collector、变更时间线和 SSE；轮询兜底 | 标准 MCP client 可调用；实时链路分段指标可观测；跨租户、脱敏和断线恢复通过 |
| M2 · 排障体验 | S3 Issues；S4 基础结构拓扑；S5 Investigation Context | golden cases 的 Issue 正确性、证据引用、拓扑 coverage 和前端下钻通过 |
| M3 · 可选数据源 | S6 Traffic；S7 Vulnerability；S8 Helm/GitOps 漂移 | 每个数据源都有无数据、过期、部分结果和权限隐藏状态；不影响首期闭环 |
| M4 · 独立能力 | S9 Web Terminal 或 S10 本地形态，按独立评审结果择一推进 | 完成单独安全/运维/发布评审，不以首期功能完成作为前置承诺 |

依赖关系：

```text
M0
 ├─→ M1：只读 MCP + 实时链路
 └─→ 契约冻结
       ├─→ M2：Issues + 拓扑 + 证据包
       └─→ M3：高级数据源

S9 / S10 与 M1-M3 解耦，单独立项评估。
```

---

## 8. 测试与验收方案

### 8.1 单元和领域测试

- Issue fingerprint 去重、恢复、重现和 unknown 状态；
- Evidence coverage、truncated、stale、rbac_withheld 语义；
- 事件类型和 resource version 处理；
- 结构边生成规则；
- MCP 参数、预算、权限和脱敏；
- Redis Stream 幂等、重试和死信策略。

### 8.2 集成测试

- Kubernetes watch 初始 list、watch、bookmark、delete；
- resource version 过期后的全量重同步；
- collector lease 和多实例故障接管；
- MySQL 当前投影、事件、变更和 Issue 生命周期；
- Redis 不可用时的回退；
- SSE 重连和权限重新校验。

### 8.3 MCP 协议测试

使用标准 MCP client 验证：

- 工具目录只包含当前用户可用工具；
- 跨租户、跨项目和无权限资源拒绝；
- 敏感字段不出现在结果和错误信息；
- 分页、数量限制和字节预算生效；
- `unknown`、`incomplete`、`truncated` 和 `rbac_withheld` 可以被客户端识别。

### 8.4 实时性指标

必须分段记录：

```text
API Server event time
→ collector receive time
→ canonical state commit time
→ detector evaluation time
→ SSE send time
→ browser render time
```

“5 秒内可见”不能只依赖一个前端总耗时数字。

### 8.5 正确性和安全验收

- 使用 CrashLoopBackOff、ImagePullBackOff、节点版本不一致、资源删除和重建等 golden cases；
- 验证严重度、指纹、恢复和 occurrence 数量；
- 验证所有 Issue 结论均可追溯到 evidence；
- 验证跨租户、跨项目、跨集群和无权限资源的负向用例；
- 对事件、日志摘要、ConfigMap、Secret、MCP 输出和 SSE payload 做敏感信息扫描；
- 三端页面、Proto 生成、菜单权限和四语回归按项目链路执行：

```text
make gen
make check
make i18n-check i18n-verify
```

---

## 9. 风险与回滚措施

| 风险 | 等级 | 缓解 | 回滚 |
| --- | --- | --- | --- |
| watch 导致 API Server 压力、断连或内存增长 | 高 | 按集群灰度、连接和资源类型限额、collector ownership、压测门禁、轮询兜底 | 关闭实时采集，回退轮询；必要时关闭指定资源类型 |
| 多实例重复采集 | 高 | cluster lease、heartbeat、接管超时和重复事件监控 | 禁用新增 collector，保留原 Monitor 路径 |
| resource version 过期造成状态不一致 | 高 | checkpoint、全量 resync、版本校验和 resync 指标 | 标记数据为 stale/unknown，暂停增量推送，等待重同步 |
| MCP 越权或敏感泄露 | 高 | 领域权限校验、工具 catalog 过滤、redact、负向集成测试 | 关闭 MCP 或只保留经过验证的只读工具 |
| Redis Stream 积压或不可用 | 高 | consumer group、ack/retry/DLQ、积压告警、非 Redis 事实源 | 暂停异步广播，使用数据库投影和轮询恢复 |
| SSE 事件风暴压垮前端 | 中 | 资源级合并、批处理、节流、事件类型过滤和客户端退避 | 关闭广播，前端回退轮询 |
| Issue 误报或重复 | 高 | golden cases、detector version、fingerprint、unknown 状态和人工处置分离 | 关闭对应 detector，保留原始事件和告警 |
| 新表或索引迁移失败 | 中 | 非破坏性迁移、测试库预演、索引评估和备份 | 停止新功能读取，按版本回退迁移 |
| 菜单、权限、i18n 或生成产物不一致 | 中 | 严格执行项目生成和验证链路 | 回退对应生成提交，不手工修改生成产物 |
| Web Terminal 被滥用 | 高 | 默认关闭、独立安全评审、强 RBAC、操作审计 | 关闭功能开关和权限点 |

通用原则：新增能力默认关闭；实时、MCP、数据源和高风险功能分别灰度；数据库只做向前兼容的追加式变更；每个里程碑保留可回退版本。

---

## 10. 兼容性与迁移策略

1. **配置**：新增开关提供保守默认值，存量配置不因缺少新字段而启动失败。
2. **协议**：MCP 工具作为新增能力；Issue 和查询 RPC 采用追加式 Proto，旧客户端继续可用。
3. **数据**：新增表和索引采用追加式迁移；当前资源、事件、变更表保留；历史告警是否回填 Issue 必须单独评估，不能默认一次性全量回填。
4. **权限**：新页面、MCP 工具、SSE stream 和终端权限分开定义；移动端权限不能直接复制管理端权限。
5. **脱敏**：所有新领域 Case 复用现有脱敏策略，不能只在某一个 UI 页面做脱敏。
6. **前端**：新页面复用现有 `KubeTable`、`ResourceDetail` 和拓扑入口；SSE 失败时保持轮询或手动刷新可用。
7. **生成链路**：Proto、菜单、i18n 和前端生成产物只通过项目命令更新，不手工改生成文件。
8. **本地形态**：S10 作为独立交付物，不改变主服务部署链路和线上数据模型，除非另行评审通过。

---

## 11. 评审检查清单

### 设计和事实

- [ ] 当前 watch 实现、Monitor 生命周期和 SSE 底座事实已被正确描述；
- [ ] Radar 对齐范围已从“模块清单”收敛为“实时数据和证据闭环”；
- [ ] Issue、Evidence、Timeline、Topology、Investigation Context 契约已评审；
- [ ] 首期关键资源和 golden cases 已确认；
- [ ] D1-D6 已验证或转为明确决策。

### MCP 和实时链路

- [ ] MCP transport 的 endpoint/catalog 能力已经通过实际测试确认；
- [ ] 首期只读工具清单、字段、分页、预算和脱敏规则已确认；
- [ ] collector ownership、checkpoint、resync 和轮询兜底已确认；
- [ ] Redis Stream 的 consumer、ack、retry、DLQ、保留期和降级已确认；
- [ ] SSE stream、事件类型和租户/项目/集群过滤规则已确认。

### 数据和安全

- [ ] Issue 当前投影、occurrence、evidence 和 acknowledgement 已拆分；
- [ ] 结构边和流量边没有混用同一生命周期；
- [ ] 多租户、RBAC、Secret 脱敏和 SSE 重连负向用例已准备；
- [ ] 新表、索引、数据保留和迁移窗口已通过评审；
- [ ] Web Terminal 和本地形态已从首期排期中隔离。

### 交付和验证

- [ ] 里程碑以退出条件而不是固定周数作为推进门槛；
- [ ] 每个阶段有独立特性开关和回滚方案；
- [ ] `make gen`、`make check`、`make i18n-check i18n-verify` 验证链路已纳入计划；
- [ ] 三端权限、菜单、RPC 和页面回归范围已确认。

---

## 附录 A · 关键事实索引

| 结论 | 依据 |
| --- | --- |
| 业务 MCP 注册当前为空 | `backend/internal/server/manager/admin/v1/register.go`、`backend/internal/server/manager/app/v1/register.go` 中的 `RegisterMCP` |
| MCP/SSE 配置已存在 | `backend/configs/server.yaml` 中的 `server.mcp` 和 `server.sse` |
| 当前存在资源 watch 实现 | `backend/internal/task/monitor.go`、`backend/internal/task/resource_watch.go` |
| 当前仍有周期性 Monitor 任务 | `base_job` 中的 `manager.kube.Monitor` 配置和资源采集任务链路 |
| 已有资源变更时间线基础 | `resource_change` 及其 `field_diffs`、变更分类和资源版本字段 |
| 当前拓扑以 `related_uid` 列表关联为主 | `frontend/admin/packages/modules/manager/src/views/kube/topology/index.vue` |
| 已有诊断和升级评估能力 | `backend/internal/task/assessment.go`、`kube-kit/diagnostics` |
| 已有应用发布和版本 diff 能力 | `cluster_service.proto` 及相关发布 Case |
| 项目生成与验证链路 | `Makefile`、`docs/开发与验证.md` |

---

## 附录 B · 本次修订摘要

相对于 v1.0，本版本做了以下关键调整：

1. 将“当前没有 watch”修正为“已有任务级 watch，但缺少长期共享 collector/cache 和 SSE 业务闭环”；
2. 将 Issue 从单表 CRUD 模型调整为当前投影、occurrence、evidence 和用户处置的分层模型；
3. 将 `diagnose_cluster` 调整为有预算、有边界的 resource/Issue investigation context；
4. 将 MCP 双 endpoint 从确定方案改为待验证决策，首期只读 catalog 优先；
5. 增加 collector ownership、resource version resync、Redis Stream 语义和 SSE 权限过滤；
6. 将结构拓扑和流量拓扑拆开；
7. 将“复制 prompt”重新定义为证据包导出，不再等同于 AI 已完成诊断；
8. 将 Web Terminal 和本地优先形态从首期排期中隔离；
9. 将固定周数计划改为以契约、golden cases、安全和运行时退出条件推进；
10. 增加分段实时性指标、Issue golden cases、证据完整性和多租户负向测试。
