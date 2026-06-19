# Agent Governance 设计文档

> ArkGateway × DeerFlow 深度融合方案：Agent 流量治理（Agent Governance）闭环。  
> 前置阅读：[PROJECT_FINAL_PLAN.md](./PROJECT_FINAL_PLAN.md)（MaaS 网关 Alpha 基线）  
> 权威文档：本文取代原 `AGENT_INTEGRATION_PLAN.md`，Agent 相关设计与实现均以本文为准。

---

## 1. 背景与问题

### 1.1 生产环境中的 Multi-Agent 黑盒

DeerFlow 等 Multi-Agent 系统在运行长周期任务（Deep Research、数据分析、报告生成）时，底层可能包含数个甚至数十个 Sub-Agent 自发并发、协同、反思、重试和纠错。

对企业管理层而言，这是一个**算力消耗黑盒**：

- 只知道任务在运行，不知道已经花了多少钱；
- 无法在任务中途拦截陷入死循环（Infinite Loop）的失控智能体；
- 无法按 Sub-Agent、模型、任务维度做成本归因与异常诊断。

### 1.2 融合定位

| 组件 | 角色 |
|------|------|
| **ArkGateway** | Agent 流量治理数据面：上下文解析、在途计量、预算熔断、审计落账 |
| **DeerFlow（二开）** | Agent 运行时 + 一等公民客户端：编排、Sub-Agent、强制注入业务上下文 |
| **Java Admin / Billing** | 预冻结 / 精确结算 / Agent 维度审计与分析 |

**一句话**：DeerFlow 负责「跑 Agent」，ArkGateway 负责「管 Agent 花了多少钱、何时该停」。

### 1.3 与 PROJECT_FINAL_PLAN 的关系

本文是 Alpha 基线完成后的 **Phase 2 扩展**，不替代原有 MaaS 网关能力。以下设计**有意演进**原方案的两条约束：

| 原 Alpha 约束 | Agent Governance 演进 | 理由 |
|---------------|----------------------|------|
| Gateway 不读 `model_price` | Gateway 本地缓存 `model_price` 做**估算** | 在途预算熔断必须实时估算 |
| Gateway 不做同步扣费 | Gateway 写 Redis **在途 consumed** | 非最终扣费，是 Session 级监控与熔断 |
| 计费仅在流结束后 | 增加**预冻结 + 在途累加 + 精确结算**三阶段 | 长周期 Agent 任务必需 |

最终扣费仍以 Billing Engine 消费 Kafka、按真实 `usage` 计算 `costUnits` 为准；Gateway 估算仅服务于熔断，不作为财务结算依据。

---

## 2. 总体架构

```text
┌─────────────────────────────────────────────────────────────────┐
│  DeerFlow（二开治理平台）                                         │
│  ┌─────────────┐  ┌──────────────┐  ┌─────────────────────────┐ │
│  │ 任务发单     │  │ Header 注入   │  │ Sub-Agent 编排           │ │
│  │ 预算输入     │  │ SDK 层强制    │  │ Parent-Run 链路          │ │
│  └──────┬──────┘  └──────┬───────┘  └───────────┬─────────────┘ │
│         │                │                       │               │
│         │  POST reserve  │  LLM 请求 + Headers   │               │
└─────────┼────────────────┼───────────────────────┼───────────────┘
          │                │                       │
          ▼                ▼                       │
┌─────────────────┐  ┌─────────────────────────────────────────────┐
│ Java Admin      │  │ Go Edge Gateway（Agent Governance 增强）      │
│ · 预冻结/结算    │  │ Auth → AgentContext → RateLimit →           │
│ · agent_session │  │ BalancePrecheck → AgentBudgetPrecheck →       │
│ · 分析 API      │  │ Router → SSE Proxy（逐 Chunk 估算）→          │
└────────┬────────┘  │ Budget Circuit Break → BillingEvent           │
         │           └──────────────────────┬──────────────────────────┘
         │                                  │ Kafka
         │                                  ▼
         │           ┌─────────────────────────────────────────────┐
         └──────────►│ Java Billing Engine                          │
                     │ 精确扣费 · billing_ledger Agent 维度落账       │
                     └─────────────────────────────────────────────┘
```

### 2.1 Agent Governance 闭环

```text
1. 发单预冻结   DeerFlow 启动任务 → Admin 冻结 budget → Redis 写入 Session 预算
2. 在途累加     每次 LLM SSE Chunk → Gateway 估算 → Redis consumed 原子递增
3. 动态熔断     consumed ≥ limit → Gateway 主动断流 + 错误 Chunk + 通知 DeerFlow
4. 精确结算     任务结束 → Admin settle → 释放 frozen → Billing 按真实 usage 扣费
5. 多维审计     billing_ledger / request_log 按 Session / Run / Agent 归因
```

---

## 3. Agent 上下文 Header 协议

DeerFlow 二开层必须在**所有**发往 ArkGateway 的 LLM HTTP 请求中注入以下 Header。注入点：LangChain callback 或 httpx transport wrapper，业务代码无感。

### 3.1 Header 定义

| Header | 必填 | 说明 | DeerFlow 映射 |
|--------|------|------|---------------|
| `Authorization` | ✅ | `Bearer <gateway-api-key>` | 租户/用户 Gateway Key |
| `X-Ark-Trace-Id` | ✅ | 单次 LLM 调用唯一 ID | 新建 UUID |
| `X-Ark-Agent-Session-Id` | ✅ | 任务级 ID（用户眼中「一次任务」） | `thread_id` |
| `X-Ark-Agent-Run-Id` | ✅ | Run 级 ID（Lead / Sub-Agent 一次执行） | LangGraph `run_id` |
| `X-Ark-Agent-Name` | ✅ | 当前 Agent 身份 | `lead_agent` / sub-agent 名称 |
| `X-Ark-Agent-Parent-Run-Id` | Sub-Agent 必填 | 父 Run ID，构建调用树 | sub-agent dispatch 时注入 |
| `X-Ark-Agent-Task-Name` | 推荐 | 人类可读任务名 | 用户输入 / 任务标题 |
| `X-Ark-Budget-Reservation-Id` | 有预算时必填 | 关联预冻结记录 | Admin `reserve` API 返回 |
| `X-Ark-Agent-Depth` | 推荐 | 调用深度（根=0） | 每 dispatch sub-agent +1 |

### 3.2 调用树示例

```text
Session: thread-abc  任务名="Q4市场分析"
├── Run: run-001  agent=lead_agent
│   ├── Run: run-002  agent=web-search-agent      parent=run-001  depth=1
│   ├── Run: run-003  agent=data-clean-agent        parent=run-001  depth=1
│   └── Run: run-004  agent=report-writer-agent     parent=run-001  depth=1
```

### 3.3 Gateway 校验策略

- **Agent 专用 Key**（`api_key.agent_mode = true`，见 §6.1）：缺少 `X-Ark-Agent-Session-Id` / `X-Ark-Agent-Run-Id` / `X-Ark-Agent-Name` 时返回 `400`。
- **普通 Key**：Header 缺失时按传统 API 调用处理，Agent 字段留空，向后兼容。

---

## 4. Go Gateway 改造

### 4.1 Filter 链演进

```text
原 Alpha 链：
Auth → RateLimit → BalancePrecheck → Router → CB → SSE Proxy → BillingEvent

Agent Governance 链：
Auth → AgentContextParse → RateLimit → BalancePrecheck
     → AgentBudgetPrecheck → Router → CB → SSE Proxy（+ InFlightEstimator）
     → BudgetCircuitBreak → BillingEvent
```

### 4.2 AgentContext Filter

**职责：**

1. 解析 §3.1 Header，写入 `AgentCallContext`（挂 `context.Context`）。
2. 校验 Agent 专用 Key 的 Header 完整性。
3. 将 Agent 字段写入 `request_log`（同步审计，不阻塞 SSE）。

**`AgentCallContext` 结构：**

```go
type AgentCallContext struct {
    TraceID              string
    AgentSessionID       string
    AgentRunID           string
    AgentParentRunID     string
    AgentName            string
    AgentTaskName        string
    AgentDepth           int
    BudgetReservationID  string
}
```

### 4.3 AgentBudgetPrecheck Filter

**职责：**

1. 若请求携带 `X-Ark-Budget-Reservation-Id`，从 Redis 读取 `budget:session:{sessionId}`。
2. 若 Session 不存在或 `status = TERMINATED`，返回 `402` + `agent_budget_invalid`。
3. 若 `consumed >= limit`（预检，防并发穿透），返回 `402` + `agent_budget_exceeded`。
4. 递增 Session 调用计数（死循环检测，见 §5.3）。

### 4.4 SSE Proxy：在途估算（InFlightEstimator）

在 **逐行 SSE 转发** 旁路启动轻量协程，**不阻塞 Flush**：

```text
每收到一行 SSE data:
  1. 解析 delta content → heuristic 估算新增 completion tokens
  2. 若 chunk 含 usage → 用真实值覆盖估算
  3. Redis Lua: INCRBY budget:session:{sessionId}:consumed_estimated
  4. 可选: INCRBY agent:run:{runId}:consumed_estimated
  5. 若 consumed_estimated >= limit → 触发 Budget Circuit Break（§5.2）
```

**估算规则（保守，略高估）：**

- 输入 token：请求体 messages 在 Auth 阶段已粗算，记入 Session 基线。
- 输出 token：按 SSE delta 字符数 / 语言 heuristic（中文约 1.5 char/token，英文约 4 char/token）。
- 单价：Gateway 本地 `sync.Map` 缓存 `model_price`（Admin Pub/Sub 热更新），仅用于估算。

> Gateway **不算最终 costUnits**；估算仅用于熔断判断。流结束后 BillingEvent 携带真实 token，Billing Engine 精确算费。

### 4.5 Budget Circuit Break

触发条件：`budget:session:{sessionId}:consumed_estimated >= limit`

**行为（按序，不可打乱）：**

1. `cancel(upstreamCtx)` — 立即取消上游请求。
2. 向客户端写入 SSE error chunk（若尚未 `[DONE]`）：

```json
data: {"error":{"code":"agent_budget_exceeded","message":"Agent budget exceeded, force terminated by Ark Gateway.","session_id":"thread-abc","reservation_id":"br-xyz","consumed_units":5000001,"limit_units":5000000}}
```

3. 发送 `data: [DONE]`。
4. 设置 Redis `budget:session:{sessionId}:status = TERMINATED`。
5. BillingEvent 标记 `terminatedByBudget: true`。
6. 可选：异步 POST DeerFlow webhook `POST /internal/ark/budget-exceeded`（见 §8.2）。

### 4.6 BillingEvent 扩展

在 Alpha 最小字段基础上扩展：

```json
{
  "eventId": "uuid",
  "requestId": "trace-id",
  "traceId": "trace-id",
  "tenantId": 1,
  "apiKeyId": 2,
  "userId": 5,
  "billingScope": "USER",
  "channelId": 1,
  "modelName": "qwen-max",
  "promptTokens": 128,
  "completionTokens": 512,
  "totalTokens": 640,
  "promptCacheHitTokens": 0,
  "promptCacheMissTokens": 128,
  "promptCacheWriteTokens": 0,

  "agentSessionId": "thread-abc",
  "agentRunId": "run-003",
  "agentParentRunId": "run-001",
  "agentName": "data-clean-agent",
  "agentTaskName": "Q4市场分析",
  "agentDepth": 1,
  "budgetReservationId": "br-xyz",

  "estimatedCostUnits": 12500,
  "terminatedByBudget": false,
  "costUnits": 0
}
```

`costUnits` 仍为 `0`，由 Billing Engine 计算；`estimatedCostUnits` 仅供审计对比估算偏差。

---

## 5. 在途费用控制机制

### 5.1 三阶段预算生命周期

#### Phase 1：预冻结（Reserve）

```text
DeerFlow 用户启动任务，输入预算上限（例：50 元 = 5_000_000 units）

POST /api/agent-budget/reserve
{
  "sessionId": "thread-abc",
  "apiKeyId": 42,
  "budgetLimitUnits": 5000000,
  "taskName": "Q4市场分析"
}

Admin 逻辑：
  1. available = balance_units - frozen_units
  2. 若 available < budgetLimitUnits → 409 INSUFFICIENT_BALANCE
  3. frozen_units += budgetLimitUnits
  4. INSERT agent_session, agent_budget_reservation
  5. Redis HSET budget:session:{sessionId} limit/consumed/reservationId/status
  6. 返回 { budgetReservationId, sessionId, limitUnits }
```

#### Phase 2：在途累加（In-Flight）

Gateway SSE Proxy 逐 Chunk 估算，Redis 原子累加（§4.4）。Session 级预算**全局共享**，所有 Sub-Agent 并发调用共用同一 `limit`。

Sub-Agent 归因：`agent:run:{runId}:consumed_estimated` 独立计数，用于分析面板，不参与熔断判断。

#### Phase 3：精确结算（Settle）

```text
DeerFlow 任务结束（成功 / 失败 / 用户取消 / Gateway 熔断）

POST /api/agent-budget/settle
{
  "sessionId": "thread-abc",
  "status": "COMPLETED" | "CANCELLED" | "BUDGET_EXCEEDED"
}

Admin / Billing 逻辑：
  1. actual_cost = SUM(billing_ledger.cost_units) WHERE agent_session_id = ?
     （或等待 Billing Engine 刷完最后一波 Kafka 事件，短延迟重试）
  2. balance_units -= actual_cost
  3. frozen_units -= reservation.limit_units
  4. agent_session.status = {status}, total_cost_units = actual_cost
  5. Redis DEL budget:session:{sessionId}（或标记 SETTLED，TTL 24h）
```

**结算原则：**

- 预冻结是**上限保护**，不是精确扣款金额。
- 实际扣款 = 各 LLM 调用真实 usage 汇总。
- 若 `actual_cost < limit`：差额随 `frozen_units` 释放回到可用余额。
- 若 Gateway 熔断后仍有尾流 usage：BillingEvent 正常落账，settle 按实际汇总。

### 5.2 余额可用性公式

```text
available_units = balance_units - frozen_units
```

预冻结时检查 `available >= budgetLimitUnits`；普通 API 调用的 BalancePrecheck 仍看 `balance_units > 0`（或按策略看 available）。

### 5.3 死循环 / 失控 Agent 检测

Gateway Session 级行为检测（不依赖 DeerFlow 内部状态）：

| 规则 ID | 检测条件 | 默认阈值 | 动作 |
|---------|----------|----------|------|
| R-LOOP-01 | 5 分钟内同 Session LLM 调用次数 | > 200 | 终止 Session + 429 |
| R-LOOP-02 | 单 Run `consumed_estimated` 超 Run 上限 | 可配置 | 终止 Run |
| R-LOOP-03 | 连续 10 次调用 completion_tokens ≈ 0 | heuristic | 终止 Session |
| R-LOOP-04 | 同 request body hash 60s 内重复 > 5 次 | SHA-256 | 终止 Session |
| R-LOOP-05 | `X-Ark-Agent-Depth > maxDepth` | maxDepth=8 | 400 拒绝 |

DeerFlow 侧配合：

- 强制 `recursion_limit` 上限（建议 ≤ 100）。
- Sub-Agent dispatch 递增 `X-Ark-Agent-Depth`。
- 收到 `agent_budget_exceeded` 或 Gateway webhook 后**级联 cancel** 所有 pending sub-runs。

---

## 6. 数据模型

### 6.1 新增 / 扩展表

#### `agent_session` — 任务级元数据

```sql
CREATE TABLE IF NOT EXISTS `agent_session` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `session_id` VARCHAR(64) NOT NULL COMMENT 'DeerFlow thread_id / 任务 ID',
  `tenant_id` BIGINT NOT NULL,
  `api_key_id` BIGINT NOT NULL,
  `user_id` BIGINT DEFAULT NULL,
  `task_name` VARCHAR(256) DEFAULT NULL,
  `budget_limit_units` BIGINT NOT NULL DEFAULT 0,
  `total_cost_units` BIGINT NOT NULL DEFAULT 0 COMMENT 'Settle 后回填实际费用',
  `total_tokens` BIGINT NOT NULL DEFAULT 0,
  `llm_call_count` INT NOT NULL DEFAULT 0,
  `status` VARCHAR(16) NOT NULL DEFAULT 'RUNNING'
    COMMENT 'RUNNING / COMPLETED / CANCELLED / BUDGET_EXCEEDED / LOOP_TERMINATED',
  `started_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `finished_at` DATETIME(3) DEFAULT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_agent_session_id` (`session_id`),
  KEY `idx_agent_session_tenant_started` (`tenant_id`, `started_at`),
  KEY `idx_agent_session_api_key_started` (`api_key_id`, `started_at`),
  KEY `idx_agent_session_status` (`status`, `started_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
  COMMENT='Agent task session for budget and audit';
```

#### `agent_budget_reservation` — 预冻结记录

```sql
CREATE TABLE IF NOT EXISTS `agent_budget_reservation` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `reservation_id` VARCHAR(64) NOT NULL COMMENT 'UUID, 对应 X-Ark-Budget-Reservation-Id',
  `session_id` VARCHAR(64) NOT NULL,
  `tenant_id` BIGINT NOT NULL,
  `balance_entity_type` VARCHAR(16) NOT NULL COMMENT 'TENANT or USER',
  `balance_entity_id` BIGINT NOT NULL,
  `limit_units` BIGINT NOT NULL,
  `status` VARCHAR(16) NOT NULL DEFAULT 'ACTIVE'
    COMMENT 'ACTIVE / SETTLED / RELEASED',
  `settled_at` DATETIME(3) DEFAULT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_reservation_id` (`reservation_id`),
  KEY `idx_reservation_session` (`session_id`),
  CONSTRAINT `fk_reservation_session` FOREIGN KEY (`session_id`)
    REFERENCES `agent_session` (`session_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
  COMMENT='Budget pre-hold reservation per agent session';
```

#### `billing_ledger` 扩展

```sql
ALTER TABLE `billing_ledger`
  ADD COLUMN `agent_session_id` VARCHAR(64) DEFAULT NULL AFTER `trace_id`,
  ADD COLUMN `agent_run_id` VARCHAR(64) DEFAULT NULL,
  ADD COLUMN `agent_parent_run_id` VARCHAR(64) DEFAULT NULL,
  ADD COLUMN `agent_name` VARCHAR(128) DEFAULT NULL,
  ADD COLUMN `budget_reservation_id` VARCHAR(64) DEFAULT NULL;

CREATE INDEX `idx_billing_ledger_agent_session`
  ON `billing_ledger` (`agent_session_id`, `created_at`);
CREATE INDEX `idx_billing_ledger_agent_name`
  ON `billing_ledger` (`agent_name`, `date_hour`);
```

#### `billing_event` 扩展

```sql
ALTER TABLE `billing_event`
  ADD COLUMN `agent_session_id` VARCHAR(64) DEFAULT NULL,
  ADD COLUMN `agent_run_id` VARCHAR(64) DEFAULT NULL,
  ADD COLUMN `agent_name` VARCHAR(128) DEFAULT NULL,
  ADD COLUMN `terminated_by_budget` TINYINT NOT NULL DEFAULT 0;
```

#### `request_log` 扩展

与 `billing_ledger` 相同 Agent 维度字段，支持实时查询（不必等 Kafka 落账）。

#### `api_key` 扩展

```sql
ALTER TABLE `api_key`
  ADD COLUMN `agent_mode` TINYINT NOT NULL DEFAULT 0
    COMMENT '1=require Agent Headers; 0=optional';
```

`balance.frozen_units` 已在 Alpha DDL 预留，本方案正式启用。

---

## 7. Redis Key 规范

```text
# Session 级预算（熔断判断依据）
budget:session:{sessionId}              HASH
  limit              → budgetLimitUnits
  consumed_estimated → 在途估算累计（Gateway 写）
  reservation_id     → br-xyz
  api_key_id         → 42
  status             → RUNNING | TERMINATED | SETTLED
  call_count_5m      → 滑动窗口调用次数（R-LOOP-01）

# Sub-Agent / Run 级归因（仅分析，不参与熔断）
agent:run:{runId}:consumed_estimated    STRING  在途估算
agent:run:{runId}:call_count            STRING  调用次数

# 死循环检测
agent:session:{sessionId}:body_hash:{hash}  STRING  重复请求计数, TTL 60s

# model_price 本地缓存（Gateway 读）
config:model:price:{modelName}:{channelId}   已有前缀，Pub/Sub 热更新
```

**Session 预算 Lua 脚本（伪代码）：**

```lua
-- KEYS[1] = budget:session:{sessionId}
-- ARGV[1] = delta_estimated_units
local consumed = redis.call('HINCRBY', KEYS[1], 'consumed_estimated', ARGV[1])
local limit = tonumber(redis.call('HGET', KEYS[1], 'limit'))
if consumed >= limit then
  redis.call('HSET', KEYS[1], 'status', 'TERMINATED')
  return {0, consumed, limit}  -- 触发熔断
end
return {1, consumed, limit}
```

---

## 8. Java Admin API 契约

### 8.1 预算 API

#### `POST /api/agent-budget/reserve`

**Request:**

```json
{
  "sessionId": "thread-abc",
  "apiKeyId": 42,
  "budgetLimitUnits": 5000000,
  "taskName": "Q4市场分析"
}
```

**Response 201:**

```json
{
  "budgetReservationId": "br-uuid",
  "sessionId": "thread-abc",
  "limitUnits": 5000000,
  "status": "ACTIVE"
}
```

**Errors:** `409 INSUFFICIENT_BALANCE`, `404 API_KEY_NOT_FOUND`, `409 SESSION_ALREADY_ACTIVE`

#### `POST /api/agent-budget/settle`

**Request:**

```json
{
  "sessionId": "thread-abc",
  "status": "COMPLETED"
}
```

**Response 200:**

```json
{
  "sessionId": "thread-abc",
  "actualCostUnits": 4400000,
  "limitUnits": 5000000,
  "releasedUnits": 600000,
  "status": "COMPLETED"
}
```

#### `GET /api/agent-budget/sessions/{sessionId}`

返回 Session 详情 + Redis 在途 consumed + 各 Run 消耗分解。

#### `GET /api/agent-budget/sessions`

Query: `tenantId`, `status`, `timeStart`, `timeEnd`, `page`, `size`

### 8.2 DeerFlow Webhook（Gateway → DeerFlow，可选）

```text
POST {deerflow_internal}/internal/ark/budget-exceeded
{
  "sessionId": "thread-abc",
  "runId": "run-003",
  "reservationId": "br-xyz",
  "consumedUnits": 5000001,
  "limitUnits": 5000000
}
```

DeerFlow 收到后级联 cancel pending runs，更新 UI 状态。

### 8.3 分析 API

#### `GET /api/agent-analytics/session/{sessionId}/breakdown`

按 `agent_name` 分组返回：llm_call_count、total_tokens、cost_units、avg_ttfb_ms、circuit_break_count。

#### `GET /api/agent-analytics/agents/anomalies`

Query: `tenantId`, `timeRangeHours`, `sensitivity`

返回 token / 调用次数偏离基线的 Sub-Agent 列表。

---

## 9. DeerFlow 二开改造清单

DeerFlow 作为 ArkGateway **一等公民客户端**，改造集中在模型出口与任务生命周期。不 merge DeerFlow 源码进 ArkGateway monorepo；建议 git submodule 或独立 fork 仓库。

### 9.1 目录结构（fork 内新增）

```text
backend/packages/harness/deerflow/ark/
  header_injector.py       # LangChain AsyncCallbackHandler，注入 §3.1 Headers
  budget_client.py         # 调 Admin reserve / settle API
  budget_error_handler.py  # 识别 agent_budget_exceeded SSE error
  webhook_handler.py       # 接收 Gateway budget-exceeded 回调
  metrics_bridge.py        # 可选：Run 级 metrics 上报 Admin
```

### 9.2 必改模块

| DeerFlow 模块 | 改造 |
|---------------|------|
| Model Provider 层 | 所有 LLM 请求 `base_url` → ArkGateway；经 `header_injector` |
| `runtime/runs/worker.py` | Run 开始前 `reserve`（仅 Session 首个 Run）；Session 结束 `settle` |
| Sub-Agent dispatch | 注入 Parent-Run-Id、Agent-Name、Depth |
| `config.yaml` | 模型全部指向 `http://ark-gateway:8080/v1`；Key 用 Agent 专用 Gateway Key |
| 前端任务面板 | 启动任务输入预算；展示实时 consumed（轮询 Admin session API） |
| Error handler | `agent_budget_exceeded` → 友好提示 + 级联 cancel |

### 9.3 不改模块

- Sandbox / Skills / MCP 内部逻辑
- DeerFlow Gateway API（8001）— Agent 运行时，不与 ArkGateway 混淆
- LangGraph 编排核心

### 9.4 模型配置示例

```yaml
models:
  - name: qwen-max
    display_name: Qwen Max (via ArkGateway)
    use: langchain_openai:ChatOpenAI
    model: qwen-max
    api_key: $ARK_GATEWAY_AGENT_KEY
    base_url: http://ark-gateway:8080/v1
```

---

## 10. Admin Console：Agent Governance 面板

在现有 `admin-console` 新增 **Agent 治理** 模块（配置分析面板，非 Chat UI）。

| 页面 | 功能 |
|------|------|
| Session 列表 | 运行中 / 已完成 / 超预算 / 循环终止 |
| Session 详情 | 调用树、费用分解、实时在途 consumed |
| Sub-Agent 排行 | GROUP BY agent_name：token、费用、调用次数 |
| 异常检测 | 对比历史基线，标红 token 飙升 / 熔断频繁 Agent |
| 模型 × Agent 矩阵 | 交叉分析：某 Sub-Agent 配小模型却 token 异常 |

**Session 详情示例：**

```text
任务: Q4市场分析  (session: thread-abc)
预算: ¥50.00  已消耗: ¥44.00  在途估算: ¥44.20  状态: RUNNING
────────────────────────────────────────────────────────
Agent                  Calls   Tokens    Cost     备注
web-search-agent         12    28,000   ¥8.20
data-clean-agent         47   128,400  ¥31.00    ⚠ token 为均值 5x
report-writer-agent       8    22,100   ¥4.80
```

**典型查询（Admin API / BI）：**

- 「上周营销部 Q4 市场分析任务总共消耗多少钱？」→ `agent_session` + `billing_ledger` WHERE `task_name` / `session_id`
- 「data-clean-agent 子任务花了多少？」→ `billing_ledger` WHERE `agent_session_id` AND `agent_name`

---

## 11. 错误码规范

| HTTP | code | 场景 |
|------|------|------|
| 400 | `agent_headers_required` | Agent 专用 Key 缺少必填 Header |
| 400 | `agent_depth_exceeded` | `X-Ark-Agent-Depth` 超过 maxDepth |
| 402 | `agent_budget_invalid` | Reservation 不存在或 Session 已 TERMINATED |
| 402 | `agent_budget_exceeded` | 预检或熔断：预算已用尽 |
| 429 | `agent_loop_detected` | 死循环规则 R-LOOP-01 ~ 04 触发 |
| SSE | `agent_budget_exceeded` | 流式中途熔断（§4.5 error chunk） |

OpenAI 兼容错误体：

```json
{"error":{"code":"agent_budget_exceeded","message":"..."}}
```

---

## 12. 服务边界（禁止模糊）

| 服务 | Agent Governance 职责 | 禁止 |
|------|----------------------|------|
| **Go Edge Gateway** | Header 解析、在途估算、预算熔断、BillingEvent 扩展 | CRUD、最终算费、Agent 编排 |
| **Java Admin** | 预冻结/结算、agent_session、分析 API | SSE 转发、LLM 调用 |
| **Java Billing** | 精确扣费、ledger Agent 维度落账 | 在途熔断、Header 解析 |
| **DeerFlow（二开）** | Agent 编排、Header 注入、预算发单 | 直连上游 Key、绕过 Gateway |

**命名区分：**

- **ArkGateway / Go Edge Gateway**：MaaS LLM API 代理（`:8080`）
- **DeerFlow Gateway API**：Agent 运行时 API（`:8001`），二者不可混称。

---

## 13. 实施路线图

依赖 Alpha 基线（`PROJECT_FINAL_PLAN.md` Day 1–15）完成后启动。

### Stage 1 — Agent Trace（约 2 周）

- [ ] 定义 §3.1 Header 协议，DeerFlow `header_injector.py`
- [ ] Gateway `AgentContext` Filter
- [ ] `billing_ledger` / `billing_event` / `request_log` Agent 字段扩展（迁移 `V006__agent_governance.sql`）
- [ ] BillingEvent Kafka 扩展字段
- [ ] Admin Session 列表 + 基础费用查询 API

**验收：** DeerFlow 一次多 Sub-Agent 任务可在 `billing_ledger` 按 `agent_name` 归因。

### Stage 2 — Budget Reserve（约 2 周）

- [ ] `agent_session` / `agent_budget_reservation` 表
- [ ] Admin `reserve` / `settle` API
- [ ] 启用 `balance.frozen_units`
- [ ] Redis `budget:session:*` 结构
- [ ] DeerFlow 任务启动/结束对接 `budget_client.py`

**验收：** 启动 50 元预算任务后 `frozen_units` 增加；settle 后释放并按实际扣费。

### Stage 3 — In-Flight Circuit Break（约 2–3 周）

- [ ] Gateway SSE `InFlightEstimator` 旁路协程
- [ ] Gateway 本地 `model_price` 缓存（Config Pub/Sub）
- [ ] Redis Lua 原子累加 + Budget Circuit Break
- [ ] DeerFlow `budget_error_handler.py` + 级联 cancel
- [ ] 可选 Gateway → DeerFlow webhook

**验收：** 人为调低预算上限，任务中途收到 `agent_budget_exceeded` 并终止；ledger 记录 `terminated_by_budget`。

### Stage 4 — Governance Dashboard（约 1–2 周）

- [ ] admin-console Agent 治理页面
- [ ] Sub-Agent 维度 breakdown API
- [ ] 异常检测基线（§8.3 anomalies）
- [ ] 实时在途 consumed 展示

**验收：** 面板可标红「data-clean-agent token 异常偏高」类问题。

### Stage 5 — 死循环防护（约 1 周）

- [ ] R-LOOP-01 ~ 05 规则实现
- [ ] `api_key.agent_mode` 与 Depth 限制
- [ ] DeerFlow `recursion_limit` 联动

**验收：** 模拟高频重复调用，Session 被 `agent_loop_detected` 终止。

---

## 14. 迁移脚本约定

新增迁移文件：`docker/mysql/migrations/V006__agent_governance.sql`

包含 §6.1 全部 DDL（`agent_session`、`agent_budget_reservation`、`billing_ledger` / `billing_event` / `request_log` / `api_key` 扩展）。不在 Alpha `init.sql` 中直接修改，保持迁移可追溯。

---

## 15. 参考文档

| 文档 | 关系 |
|------|------|
| [PROJECT_FINAL_PLAN.md](./PROJECT_FINAL_PLAN.md) | MaaS 网关 Alpha 基线，本文为其 Phase 2 扩展 |
| [SKILL.md](./SKILL.md) | 编码规范；Agent 相关实现额外遵循本文 |
| [reference.md](./reference.md) | 快速查阅；Agent 字段以本文 §4.6、§6 为准 |
| DeerFlow 官方文档 | https://bytedance-deer-flow.mintlify.app/ — 二开基础，非治理权威 |

---

## 16. 总结

ArkGateway × DeerFlow 深度融合的核心不是「把两个项目拼在一起」，而是形成 **Agent Governance 闭环**：

1. **可计量**：Session → Run → Sub-Agent 全链路 Trace 写入 Gateway 与 Billing。
2. **可控制**：预冻结 + 在途估算 + Gateway 主动熔断，终结长周期任务的算力黑盒。
3. **可分析**：Admin 面板按任务、Sub-Agent、模型多维透视成本与异常。

DeerFlow 二开后成为 ArkGateway 的**一等公民客户端**；ArkGateway 则从业界常见的「API Key 级 MaaS 网关」升级为「Agent 流量治理平台」。
