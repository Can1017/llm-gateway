# 企业内部 MaaS Gateway 最终方案

> 面向企业和组织内部的大模型 API 统一接入、治理、限流、熔断与计费平台。  
> 本方案基于当前 `PROJECT_DESIGN.md`、`day10-sse.go` MVP 验证结果，以及“企业购买少量上游 Key，向大量员工分发内部专属 Key”的实际场景确定。

---

## 1. 背景与问题判断

### 1.1 项目背景

企业通常会在百炼、OpenAI、DeepSeek 等上游平台采购若干原始 API Key，用于内部员工、部门或业务系统调用大模型能力。

但在真实组织环境中，直接把上游 Key 分发给员工会带来明显风险：

- 原始 Key 泄露后难以及时止损。
- 无法按员工、部门、项目、用途做精细化配额。
- 无法区分谁用了多少 token、用了哪个模型、花费多少。
- 上游服务不可用时，业务系统直接暴露故障。
- 多供应商、多模型、多 Key 的调用策略分散在各业务侧，治理成本高。

因此需要一个企业内部的 MaaS Gateway：

```text
Employee / Internal App
        |
        | Authorization: Bearer <gateway-api-key>
        v
Enterprise MaaS Gateway
        |
        | 使用企业采购的上游 Key
        v
Bailian / OpenAI / DeepSeek / Other LLM Providers
```

调用方只持有 Gateway 分配的内部 Key，不接触上游原始 Key。Gateway 统一完成鉴权、限流、额度、路由、熔断、计费和审计。

### 1.2 对 new-api 类项目的差异化定位

new-api / one-api 类项目已经解决了多供应商聚合、模型映射、基础 Key 管理等问题，但对于企业内部生产级 MaaS 场景，通常还存在以下不足：

- **异步计费能力不足**：SSE 长连接下，计费如果同步写库或同步扣费，容易阻塞热路径。
- **上游高可用不足**：缺少围绕 SSE 首包超时、中途断流、熔断状态机、健康探针的完整策略。
- **精细化控制不足**：企业需要按员工、部门、项目、用途维度设置 RPM、TPM、日额度、预算和灰度策略。
- **内部治理弱**：企业更关注审计、成本归集、Key 泄露隔离、跨部门预算控制，而不是单纯对外售卖 API。

本项目不以替代所有 new-api 能力为目标，而是聚焦企业内部 MaaS 网关的关键工程问题：

1. **上游 Key 不下发**：员工只使用 Gateway Key。
2. **每个 Gateway Key 可治理**：鉴权、限流、额度、计费、审计都以内部 Key 为粒度。
3. **SSE 热路径稳定**：转发、首包探测、熔断、故障转移不能被计费或数据库操作拖慢。
4. **计费异步化**：流结束后生成事件，通过 Kafka 进入计费系统。
5. **控制面和数据面分离**：Go Gateway 做热路径，Java Admin / Billing 做复杂业务。

---

## 2. 最终项目定位

### 2.1 一句话定位

本项目是一个面向企业内部的大模型 API 治理网关，为员工和内部应用提供 OpenAI 兼容接口，并在不暴露上游原始 Key 的前提下，实现 API Key 级鉴权、限流、配额、熔断、故障转移、异步计费和审计。

### 2.2 产品边界

本项目是：

- 企业内部 MaaS Gateway。
- OpenAI 兼容 API 代理层。
- 多上游 LLM 渠道路由层。
- API Key 级治理平台。
- SSE 流式调用的高可用数据面。
- 异步计费与成本归集系统。

本项目不是：

- ChatGPT 网页聊天产品。
- 只做模型列表转发的简易代理。
- 面向公网售卖 API 的完整商业化平台。
- 替代所有 API 管理网关能力的通用 API Gateway。
- 训练、微调或模型托管平台。

### 2.3 核心用户

- 企业内部员工：使用个人 Gateway Key 调用模型，提高工作效率。
- 内部业务系统：通过 Gateway Key 接入模型能力，避免直接依赖上游供应商。
- 平台管理员：管理租户、部门、员工 Key、配额、余额、渠道、灰度和审计。
- 财务 / 成本负责人：查看部门和项目维度的大模型使用成本。
- 运维 / SRE：关注上游可用性、熔断状态、失败率、延迟和容量。

---

## 3. 需求分析

### 3.1 核心业务需求

#### 3.1.1 内部 API Key 分发

企业采购的上游 API Key 只存储在平台服务端，员工或内部系统只拿到 Gateway 分配的 Key。

要求：

- Gateway Key 与员工、部门、项目或应用绑定。
- Key 可启用、禁用、吊销、重置。
- 数据库存储 Key Hash，不存明文。
- 请求侧使用 OpenAI 标准：

```http
Authorization: Bearer <gateway-api-key>
```

#### 3.1.2 OpenAI 兼容接口

对调用方尽量保持 OpenAI SDK 兼容，降低接入成本。

第一阶段支持：

```text
POST /v1/chat/completions
```

要求：

- 支持 `stream=true`。
- 支持非流式请求。
- 支持模型名映射。
- 支持 messages 透明透传。
- 后续支持 Function Calling、Tool Calling、多模态字段透明透传。

#### 3.1.3 API Key 级限流

每个 Gateway Key 独立配置限流策略。

限流维度：

- RPM：每分钟请求数。
- TPM：每分钟 token 数。
- 日请求额度。
- 日 token 额度。
- 可选：并发连接数限制。

处理原则：

- 请求进入上游前先做 RPM 和余额预检查。
- TPM 可以用输入 token 预估值先占用，流结束后按真实 usage 修正。
- 超限返回 `429`，并尽量返回 `Retry-After`。
- 余额不足返回 `402` 或业务约定错误码。

#### 3.1.4 上游高可用

上游渠道包括百炼、OpenAI、DeepSeek 或企业自建模型服务。

要求：

- 多渠道配置。
- 主备切换。
- 权重路由。
- 灰度路由。
- 熔断状态机。
- 后台健康探针。
- SSE 首包超时故障转移。
- 调用失败和降级事件可审计。

当前 MVP 已验证：

- SSE 逐行转发。
- `http.Flusher` 实时下发。
- 首包探测。
- 百炼首包超时后自动切换 DeepSeek。
- 切换前不向客户端写响应，客户端无感知。

#### 3.1.5 异步计费

计费不能阻塞 SSE 转发热路径。

要求：

- Gateway 在流结束后生成 BillingEvent。
- BillingEvent 投递 Kafka。
- Java Billing Engine 消费 Kafka。
- Billing Engine 第一阶段使用 JDK 内置 `ConcurrentHashMap` + 双缓冲 Swap 做内存聚合，按时间窗口和容量双重触发批量刷新。
- 批量刷新使用 Redis Lua 原子扣减余额 + MySQL 批量写入账单流水，防止超扣，大幅减少网络 IO 往返。
- Kafka offset 在批量刷新成功后提交（at-least-once），失败事件进入重试或死信队列。
- Disruptor 作为第二阶段的升级路径（压测后发现 GC 或吞吐瓶颈时引入）。

#### 3.1.6 上游缓存感知计费 (Cache-Aware Billing)

主流上游供应商（OpenAI、Anthropic、DeepSeek）在 SSE 响应最后一个 `usage` chunk 中返回缓存命中信息。由于 Cache Hit / Cache Miss / Cache Write 的推理资源消耗不同，上游供应商会差异化收费。为保证内部结算精准对账，Gateway 和 Billing Engine 必须感知这些字段。

**上游厂商响应字段：**

| 供应商 | Cache Hit Token | Cache Miss/Write Token |
|---|---|---|
| OpenAI | `usage.prompt_tokens_details.cached_tokens` | `prompt_tokens` 扣除命中部分 |
| Anthropic | `usage.cache_read_input_tokens` | `usage.cache_creation_input_tokens` |
| DeepSeek | `usage.prompt_cache_hit_tokens` | `usage.prompt_cache_miss_tokens` |

要求：

- Gateway SSE Proxy 在流结束后的 `[DONE]` 前最后一个 chunk 中解析 `usage` 对象，提取缓存命中/未命中/缓存写入 token 数。
- Gateway 生成的 `BillingEvent` 携带：
  - `promptCacheHitTokens`：上游缓存命中的 prompt token 数
  - `promptCacheMissTokens`：未命中缓存的 prompt token 数
  - `promptCacheWriteTokens`：新写入上游缓存的 prompt token 数
  - 原有 `promptTokens` 保留，为三者之和的总计
  - **`costUnits` 填 0**——Gateway 是数据面，不应感知定价策略。Billing Engine 读取 `model_price` 后按三档单价分别计算费用
- `model_price` 表扩展三档 prompt 单价：
  - `prompt_price_per_1m`：基准价（Cache Miss，即最初定义的单格）
  - `prompt_price_cache_hit_per_1m`：缓存命中的 prompt token 单价（通常更低或为 0）
  - `prompt_price_cache_write_per_1m`：缓存写入的 prompt token 单价（通常高于 miss）
- `billing_ledger` 表对应的三个缓存维度字段：`prompt_cache_hit_tokens`、`prompt_cache_miss_tokens`、`prompt_cache_write_tokens`
- Billing Engine 扣费时按三档 prompt token 分别乘以对应单价后求和：
  ```
  costUnits =
    (promptCacheHitTokens  × price_cache_hit  / 1M) +
    (promptCacheMissTokens × price_base        / 1M) +
    (promptCacheWriteTokens× price_cache_write / 1M) +
    (completionTokens      × completion_price  / 1M)
  ```

**核心设计原则：Gateway 如实记录用量，Billing Engine 负责定价算费。**

Gateway 不读 `model_price`（热路径多一次 Redis IO），不算 `costUnits`（职责膨胀），只负责将上游返回的原始 token 用量忠实上报到 Kafka。定价策略变更时，Billing Engine 异步拉取最新 `model_price` 缓存后自然生效，无需通知 Gateway。

**企业运营价值：**

1. **成本透传更精准**：上游差异化收费 → 内部结算同步差异化，财务对账不扭曲。
2. **引导用户行为**：可将缓存命中 token 内部定价为 0，激励团队设计可缓存的 prompt 结构（长 system prompt + 固定前缀），减少整体 token 开销。
3. **缓存命中率分析**：`billing_ledger` 中独立记录各维度缓存 token，支持 BI Agent 按部门/用户查询缓存命中率，定向做 prompt 工程优化。

#### 3.1.7 审计与可观测性

每一次调用都应有可追踪记录。

至少记录：

- request_id / trace_id。
- api_key_id。
- tenant_id。
- model。
- upstream_channel。
- 是否 failover。
- prompt_tokens。
- completion_tokens。
- total_tokens。
- HTTP status。
- 错误码。
- TTFB。
- 总耗时。
- 创建时间。

关键运行指标：

- 请求成功率。
- 上游错误率。
- 首包超时次数。
- Failover 次数和成功率。
- 每渠道 TTFB P50 / P95 / P99。
- Kafka 积压。
- Redis 限流命中率。
- 计费延迟。

---

## 4. 总体架构设计

### 4.1 架构分层

```text
Client / Employee / Internal App
        |
        | OpenAI Compatible API
        v
Go Edge Gateway
        |
        | Kafka BillingEvent
        v
Java Billing Engine

Java Control Admin
        |
        | MySQL / Redis PubSub
        v
Go Edge Gateway Config Cache
```

系统分为三大服务：

1. **Go Edge Gateway**
  数据面，负责请求热路径：鉴权、限流、路由、SSE 转发、熔断、故障转移、事件投递。
2. **Java Control Admin**
  控制面，负责租户、员工、API Key、渠道、配额、余额、策略、灰度配置管理。
3. **Java Billing Engine**
  计费面，负责消费 Gateway 事件，聚合用量，扣减余额，生成账单流水。

### 4.2 请求主链路

```text
Request
  |
  v
Auth Filter
  |
  v
Rate Limit Filter
  |
  v
Balance Precheck Filter
  |
  v
Router / Canary / Channel Selector
  |
  v
Circuit Breaker Check
  |
  v
SSE Proxy + First Chunk Probe
  |
  v
Async Billing Event
```

### 4.3 Go Gateway 内部模块

#### Auth Filter

- 从 `Authorization: Bearer` 解析 Gateway Key。
- 对 Key 做 SHA-256 后查询本地缓存。
- 缓存未命中则查 Redis / MySQL 快照。
- Key 不存在或禁用返回 `401`。
- 命中后得到 `ApiKeyContext`：

```text
api_key_id
tenant_id
department_id
user_id
billing_scope
status
rate_limit_policy
balance_policy
allowed_models
```

`billing_scope` 决定扣费目标（`TENANT` 或 `USER`），`user_id` 在 USER 级计费时指向 `balance:user:{userId}` 的扣费实体。

#### RateLimiter Filter

- 使用 Redis Lua 实现多 Gateway 节点共享限流。
- RPM 请求进入前扣 1。
- TPM 使用预估 token 先占用。
- 流结束后按真实 usage 做修正。
- 超限不访问上游。

#### Balance Precheck Filter

- 根据 `ApiKeyContext.billing_scope` 决定读取哪个余额 Redis Key：
  - `TENANT` → `balance:tenant:{tenantId}`
  - `USER`   → `balance:user:{userId}`
- 从 Redis 读取对应余额快照。
- 余额小于等于 0 直接拒绝（返回 `402`）。
- 不在热路径同步访问 MySQL。

#### Channel Router

根据模型、租户、灰度标记和渠道状态选择上游。

支持：

- 默认主渠道。
- 备用渠道。
- 权重随机。
- Header 强制灰度。
- 跳过 OPEN 状态渠道。
- 同模型多供应商映射。

#### Circuit Breaker

每个上游渠道独立维护状态：

```text
CLOSED -> OPEN -> HALF_OPEN -> CLOSED
```

触发条件：

- 首包超时率超过阈值。
- 请求错误率超过阈值。
- 连续失败次数超过阈值。

恢复条件：

- 冷却期结束。
- 健康探针连续成功。
- HALF_OPEN 真实请求成功。

#### SSE Proxy

Proxy 采用 **共享 Failover Loop + 双模式单次尝试** 的架构，流式和非流式请求共用同一套 `failoverLoop`（路由重选、排除已失败渠道、熔断回调），仅"单次上游调用"的实现不同。

```text
┌── failoverLoop ──────────────┐
│  for attempt < 8:            │
│    resolveRoute(excluded)    │  ← 共用：初始路由 + 回源重选 + 排除
│    try(route)                │  ← 注入：streamOnce 或 syncOnce
│    if OK → circuit.success   │
│    if failoverEligible:      │
│      excluded += channelID   │
│      circuit.failure         │
│      continue                │
│    else → return error       │
└──────────────────────────────┘
```

**Streaming mode (`streamOnce`)**：核心原则不变——

- 不使用 `io.Copy` 盲转。
- 使用 `bufio.Reader.ReadString('\n')` 按 SSE 行处理。
- 每写一行立即 `Flush`。
- `DisableCompression: true` 在上游 HTTP transport。
- 首包到达前不向客户端写响应（不设 `WriteHeader(200)`）。
- 首包超时时可安全切换上游（`firstChunkTimer` 触发 → `ErrFirstChunkTimeout` → failover）。
- 一旦已向客户端发送 chunk，中途断流不做简单重放。

**Non-streaming mode (`syncOnce`)**：

非流式请求的上游在生成**全部内容后才返回完整 JSON 响应**，不存在"首包"概念。因此非流式模式采用不同的探测策略：

- `buildUpstreamBody` 中 `stream` 字段从用户原始请求透传（而不是强制 `true`）。
- `Accept: application/json` 替代 `text/event-stream`。
- 使用 `io.ReadAll` 读取上游完整响应体。
- Failover 触发条件（满足任一即切换上游并排除当前渠道）：
  - **HTTP 4xx/5xx**：上游返回错误状态码 → `ErrUpstreamUnavailable`
  - **连接失败**：TCP 握手失败或 DNS 解析失败 → `ErrUpstreamUnavailable`
  - **Read Timeout**：在 `ReadTimeoutMs` 内未完成读取 → `ErrUpstreamUnavailable`
- 成功后从完整 JSON 响应体中解析 `usage` 字段提取 token 统计。
- 代理上游的 `Content-Type` 和 HTTP 状态码到客户端。
- 流式和非流式的 `failoverLoop` 完全相同：路由重选、8 次尝试上限、排除列表、熔断回调——全部复用。

### 4.4 Java Control Admin

负责复杂业务管理：

- 租户管理。
- 部门 / 员工 / 应用管理。
- Gateway Key 创建、禁用、重置。
- 上游渠道管理。
- 模型映射管理。
- 限流策略配置。
- 余额充值。
- 灰度权重调整。
- 审计查询。

Control Admin 是 MySQL 的主要写入方，并通过 Redis Pub/Sub 通知 Gateway 刷新缓存。

### 4.5 Java Billing Engine

消费 Kafka 中的 `BillingEvent`。

**第一阶段：JDK 内置内存聚合（不引入 Disruptor）**

```text
Kafka Consumer Threads (多分区并行)
  |
  v
ConcurrentHashMap<AggregateKey, WindowAccumulator>
  |
  | 双缓冲 Swap（时间 / 容量双重触发）
  v
Batch Flush → Redis Lua 批量原子扣减 → MySQL 批量写入账单流水
```

**聚合键与累加器设计：**

```java
// 聚合键：决定了批处理的合并粒度
record AggregateKey(long tenantId, long apiKeyId, String model,
                    long channelId, String dateHour) {}

// 窗口累加器：只存聚合值，不存原始事件
class WindowAccumulator {
    AtomicLong promptTokens = new AtomicLong();
    AtomicLong completionTokens = new AtomicLong();
    AtomicLong requestCount = new AtomicLong();
    AtomicLong totalCostUnits = new AtomicLong();
    volatile long lastFlushTime;
}
```

**刷新触发策略（满足任一即触发）：**

1. **时间触发**：距离上次刷新超过 5 秒（保障低峰期账单延迟可控）。
2. **容量触发**：`ConcurrentHashMap` 中累积的聚合 Key 超过 1000 个（控制内存使用）。
3. **积压触发**：未处理事件总数超过 10000 个（高峰期保护）。

**双缓冲 Swap 机制：**

之所以不直接在遍历时 `clear()` Map，是因为遍历期间新事件仍可能写入——会导致数据丢失。正确做法：

```java
// 创建快照，原子替换，然后异步处理快照
//ConcurrentHashMap<AggregateKey, WindowAccumulator> snapshot = activeMap;
//activeMap = new ConcurrentHashMap<>();
//executor.submit(() -> flushSnapshot(snapshot));
```

**关键设计：**

- Gateway 不直接做复杂扣费。
- Gateway 发出的 `BillingEvent` 携带 `api_key_id`、`tenant_id`、`user_id`、`billing_scope`，以及三类 prompt 缓存 token 用量（`promptCacheHitTokens`、`promptCacheMissTokens`、`promptCacheWriteTokens`）。`costUnits` 填 0，由 Billing Engine 读取 `model_price` 后计算实际费用——Gateway 只负责如实上报原始用量，不感知定价策略。
  - `TENANT` → 扣减 `balance:tenant:{tenantId}`，`billing_ledger.balance_entity_type = TENANT`，`balance_entity_id = tenantId`
  - `USER`   → 扣减 `balance:user:{userId}`，`billing_ledger.balance_entity_type = USER`，`balance_entity_id = userId`
- Billing Engine 按 `(tenantId, apiKeyId, model, channelId, dateHour)` 聚合，大幅减少 Redis 往返和网络 IO。聚合键不区分 `billing_scope`——同一 Key 的所有事件必然路由到同一余额池。
- Billing Engine 扣费时以 `(billingEvent.modelName, billingEvent.channelId)` 查 `model_price`，实现**渠道级精准定价**。同一 gateway 模型名通过不同渠道提供服务时，各自使用对应渠道的定价策略——这在 cost passthrough 模式下尤为关键（百炼和 DeepSeek 采购价不同，内部结算价也不同）。定价变更时 Billing Engine 异步拉取 Redis 最新缓存后自然生效，无需通知 Gateway。
- 批量 Redis Lua 扣费：一条 Lua 脚本处理一个批次的余额操作，保证原子性。
- MySQL 批量 INSERT 账单流水：一个 batch 写入多条 ledger 记录。
- Kafka offset 在批量刷新 **成功后** 提交（at-least-once），确保进程崩溃时未计费事件可重放。
- 优雅关闭时注册 ShutdownHook，flush 剩余未处理数据。
- Redis Lua 脚本以 `requestId` 做幂等键，防止 Kafka 重放导致的重复扣费。

**第二阶段升级路径（压测后发现 GC 或吞吐瓶颈时）：**

- 引入 Disruptor RingBuffer 替代 `ConcurrentHashMap` 的 Key 对象分配。
- 对象池复用 `AggregateKey` / `WindowAccumulator`。
- 架构上聚合逻辑和刷新机制不变，只替换中间的缓冲实现。

---

## 5. 数据设计概要

### 5.1 核心实体

- `tenants`：企业租户或组织。
- `departments`：部门，可选。
- `users`：员工或内部系统账号。
- `api_keys`：Gateway 分配的内部 Key，包含 `billing_scope` 字段（`TENANT` 或 `USER`），决定扣费时走租户余额池还是用户余额池。
- `api_key_rate_limits`：Key 级 RPM / TPM / 日额度策略。
- `balances`：余额快照，支持 `TENANT`、`USER`、`API_KEY`（预留）三种实体类型，以 `(entity_type, entity_id)` 唯一标识一个余额账户。
- `channels`：上游渠道，如百炼、OpenAI、DeepSeek。
- `model_mappings`：对外模型名 → 上游渠道 + 上游模型名的路由映射，每个映射绑定一个 `channel_id`。
- `model_prices`：内部结算单价，以 `(model_name, channel_id)` 唯一标识一个定价实体。同一 gateway 模型名在不同渠道可以设置不同价格（如百炼渠道的 gpt-4 和 DeepSeek 渠道的 gpt-4 内部结算价不同），按 prompt cache miss / cache hit / cache write 三档及 completion 四维定价。
- `request_logs`：请求审计日志。
- `failover_events`：熔断降级事件。
- `billing_events`：计费事件归档。
- `billing_ledgers`：扣费流水，记录 `prompt_cache_hit_tokens`、`prompt_cache_miss_tokens`、`prompt_cache_write_tokens`、`completion_tokens` 四维 token 用量。

### 5.2 Key 存储原则

- Gateway Key 明文只在创建时返回一次。
- 数据库存储 `key_hash`。
- 日志只记录 `key_prefix`。
- 上游原始 Key 加密存储。
- 配置下发到 Gateway 时只下发必要的渠道凭据。

### 5.3 Redis Key 设计

```text
auth:apikey:{hash}                 -> ApiKeyContext JSON
quota:apikey:{apiKeyId}:daily_req  -> daily request quota
quota:apikey:{apiKeyId}:daily_tok  -> daily token quota
rate:apikey:{apiKeyId}:rpm         -> token bucket hash
rate:apikey:{apiKeyId}:tpm         -> token bucket hash
balance:tenant:{tenantId}          -> balance units (tenant pool)
balance:user:{userId}              -> balance units (user pool)
circuit:channel:{channelId}        -> optional shared circuit state
config:version                     -> global config version
config:channel:{channelId}         -> ChannelConfigSnapshot JSON
config:model:mappings:{modelName}  -> active ModelMapping snapshot JSON
config:model:price:{modelName}:{channelId} -> ModelPrice snapshot JSON
```

熔断状态第一阶段可以只放 Gateway 进程内存；多副本一致性不是第一阶段强需求。后续如需跨节点共享，可将状态摘要写入 Redis。

### 5.4 内部结算与财务级定价策略 (Internal Transfer Pricing)

本系统摒弃传统开源网关模糊的”虚拟倍率”计费，采用以十万分之一法币（Micro-currency）为基准的绝对值定价模型。平台超管通过 Java Control Admin 独立维护各模型的单价策略。

**定价粒度**：以 `(model_name, channel_id)` 唯一标识一个定价实体，而非仅按 `model_name`。同一 gateway 模型名经不同上游渠道提供服务时（如 gpt-4 既映射到百炼 qwen-max 又映射到 DeepSeek deepseek-chat），可各自设置独立的四档单价。Billing Engine 扣费时根据 `BillingEvent` 中的 `(modelName, channelId)` 查询对应定价，实现渠道级精准成本透传。

**定价维度：**

每个 `(model_name, channel_id)` 支持四个独立单价：

| 单价字段 | 含义 | 示例（gpt-4 @ 百炼） | 示例（gpt-4 @ DeepSeek） |
|---|---|---|---|
| `prompt_price_per_1m` | Cache Miss 基准价 | 4,000,000 (¥40/1M) | 1,000,000 (¥10/1M) |
| `prompt_price_cache_hit_per_1m` | 上游缓存命中的 prompt token 单价 | 2,000,000 (¥20/1M) | 0 (¥0/1M) |
| `prompt_price_cache_write_per_1m` | 新写入上游缓存的 prompt token 单价 | 5,000,000 (¥50/1M) | 1,000,000 (¥10/1M) |
| `completion_price_per_1m` | Completion token 单价 | 12,000,000 (¥120/1M) | 2,000,000 (¥20/1M) |

**定价模型**：`costUnits = (hitTokens × hitPrice + missTokens × basePrice + writeTokens × writePrice + completionTokens × completionPrice) / 1,000,000`

**此架构赋予了企业极大的管控弹性，支持四种核心运营模式：**

- 上游成本透传 (Cost Passthrough)：超管随上游供应商（如百炼）调价而同步更新所有四档价格，实现财务精准对账。
- 恒定内部结算价 (Fixed Internal Pricing)：屏蔽外部价格战干扰，向各业务线提供稳定的内部算力结算价，保障部门预算的稳定性。
- 价格杠杆与算力补贴 (Subsidies & Promotions)：通过将自研模型定价为 0，或提高昂贵外采模型的单价，利用价格杠杆引导企业内部的流量走向。
- 缓存优化激励 (Cache Incentive)：将 `prompt_price_cache_hit_per_1m` 设为 0 或远低于基准价，激励各部门优化 prompt 缓存策略，降低整体 token 成本。

---

## 6. 关键技术决策

### 6.1 Go 负责数据面

理由：

- goroutine 适合大量 SSE 长连接。
- 标准库 HTTP 对流式代理控制力强。
- 热路径逻辑更容易保持轻量。
- 可以避免 JVM 服务承载大量长连接的资源压力。

### 6.2 Java 负责控制面和计费面

理由：

- Spring Boot 适合复杂业务 CRUD、事务、权限、后台管理。
- Java 生态中 Kafka、批处理、Spring Boot 企业集成更成熟。
- Billing Engine 与 Control Admin 业务复杂度高于 Gateway 热路径。

### 6.3 计费必须异步

SSE 转发时，主 goroutine 只负责读上游、写下游、记录轻量统计。复杂扣费放到流结束后异步事件中。

这样即使 Kafka 或 Billing Engine 短暂抖动，也不会直接拖慢每个 chunk 的下发。

### 6.4 首包超时优先 Failover（流式）/ HTTP 错误优先 Failover（非流式），不同源重试

**流式请求：**

首包超时说明当前上游已经在时延或可用性上不满足要求。默认策略应是：

```text
主源首包超时 -> 关闭主源连接 -> 选择下一个可用源 -> 重新建立 SSE
```

不建议对同一源做同等时长重试，否则用户等待时间会成倍增加。

**非流式请求：**

非流式上游在生成全部内容后才返回完整 JSON 响应，Gateway 只能监测以下异常并触发换源：

- HTTP 4xx/5xx 错误码
- TCP 连接失败 / DNS 解析失败
- Read Timeout（在配置的 `readTimeoutMs` 内未完成读取）

流式和非流式的 failover 循环完全共用同一套 `failoverLoop`——路由重选、排除已失败渠道、8 次尝试上限、熔断回调——仅"单次上游调用"的实现不同（`streamOnce` vs `syncOnce`）。

### 6.5 中途断流不作为第一阶段无感续写目标

文档中提到中途断流后从断点续写，但这在真实 LLM SSE 中风险很高：

- 已输出内容不可回滚。
- 上游不一定支持相同 request 的续传。
- 新上游可能生成不同后续内容。
- Function Calling / Tool Calling 中途切换可能破坏协议一致性。

因此最终方案建议：

- 第一阶段只保证“首包前无感 Failover”。
- 中途断流记录错误并关闭流。
- 后续再研究是否支持特殊模型或特殊协议下的续写。

---

## 7. 15 Day 开发计划

目标：15 天内完成一个可演示、可压测、架构边界清晰的企业 MaaS Gateway Alpha 版本。  
范围聚焦：Go Gateway 数据面 + Java Admin 基础控制面 + Java Billing Engine 最小闭环。

### Day 1：工程初始化与边界确认 (已完成)

交付：

- 创建多模块仓库结构。
- 确定服务边界：gateway、admin、billing。
- Docker Compose 包含 MySQL、Redis、Kafka。
- 明确 OpenAI 兼容接口范围。

验收：

- 所有服务可本地启动。
- README 写明本地开发启动流程。

### Day 2：数据库基础模型

交付：

- MySQL DDL：tenant、user、admin_user、api_key、channel、model_mapping、rate_limit、balance。
- 初始化测试数据。

验收：

- 一键初始化数据库。
- 能创建租户、API Key、渠道测试数据。

### Day 3：Java Control Admin 基础 CRUD

交付：

- 租户 CRUD。
- API Key 创建与禁用。
- API Key 明文只返回一次。
- 数据库存储 key hash。

验收：

- 可通过 REST API 创建租户和 Gateway Key。
- 禁用 Key 后 Gateway 应能拒绝请求。

### Day 4：Go Gateway OpenAI 兼容入口

交付：

- `POST /v1/chat/completions`。
- 支持 `stream=true`。
- 解析 `Authorization: Bearer`。
- 请求体透明透传基础字段。

验收：

- OpenAI SDK 或 curl 可通过 Gateway 调用。
- 未携带 Key 返回 401。

### Day 5：ApiKey 鉴权缓存

交付：

- Gateway 本地 `sync.Map` 缓存 ApiKeyContext。
- 缓存 miss 回源 Redis / MySQL。
- Key 禁用后可通过缓存失效生效。

验收：

- 正常 Key 放行。
- 禁用 Key 拒绝。
- 热路径命中缓存时不访问数据库。

### Day 6：Redis RPM 限流

交付：

- Redis Lua Token Bucket。
- 每 Key 独立 RPM。
- 超限返回 429。
- 返回 Retry-After。

验收：

- 单 Key 并发压测时 RPM 生效。
- 多 Key 之间互不影响。

### Day 7：TPM 与日额度预占

交付：

- 输入 token 粗估。
- TPM 预占。
- 日请求数和日 token 数限制。
- 余额预检查。

验收：

- token 额度不足时不访问上游。
- Redis 原子脚本防止并发超用。

### Day 8：SSE 转发核心

交付：

- 按 SSE 行读取。
- `http.Flusher` 实时写回。
- 下游断开时取消上游请求。
- 记录 TTFB 和总耗时。

验收：

- curl `-N` 可实时看到 chunk。
- 客户端断开后上游连接被关闭。

### Day 9：首包探测与主备 Failover

交付：

- 首包超时配置。
- 主源超时后切换备用源。
- 切换前不向客户端写响应。
- `failover_events` 落库。

验收：

- 人为降低超时时间可触发降级。
- 客户端仍收到正常 SSE。
- 数据库记录降级事件。

### Day 10：熔断状态机

交付：

- 每渠道 `CLOSED / OPEN / HALF_OPEN`。
- 失败窗口统计。
- OPEN 状态跳过渠道。
- HALF_OPEN 放行探测请求。

验收：

- 主源连续失败后进入 OPEN。
- 新请求直接走备用。
- 冷却期后可恢复。

### Day 11：健康探针与 ChannelRouter

交付：

- 每渠道后台健康探针。
- 连续成功恢复状态。
- 权重路由。
- Canary Header 强制路由。

验收：

- 探针不阻塞热路径。
- 权重分布符合预期。
- OPEN 渠道不会被选中。

### Day 12：Kafka BillingEvent

交付：

- Gateway 流结束后生成 BillingEvent。
- Kafka Producer。
- 失败重试或本地降级日志。
- 事件包含 token、渠道、Key、租户、trace_id。

验收：

- 每次成功调用产生一条 Kafka 事件。
- Gateway 不因 Kafka 短暂不可用而阻塞 chunk 转发。

### Day 13：Java Billing Engine 最小闭环

交付：

- Kafka Consumer。
- 基于 ConcurrentHashMap 的内存聚合（双缓冲 Swap + 批量刷新）。
- 事件解析。
- Redis Lua 余额扣减。
- MySQL billing ledger 写入。

验收：

- 调用完成后余额被扣减。
- 账单流水可查询。
- 重复事件具备幂等保护。

### Day 14：配置热推送

交付：

- Admin 修改 Key / 限流 / 渠道配置后写 MySQL。
- Redis Pub/Sub 广播配置变更。
- Gateway 收到后清理本地缓存。

验收：

- 禁用 Key 无需重启 Gateway 即生效。
- 调整限流策略无需重启 Gateway 即生效。
- 调整渠道权重后新请求按新配置路由。

### Day 15：联调、压测与交付

交付：

- 完整链路联调。
- SSE 并发压测。
- Redis 限流压测。
- Failover 演示脚本。
- 计费闭环演示脚本。
- 最终 README 和架构图。

验收：

- Gateway 支持基础并发 SSE。
- 限流、余额、计费、熔断、故障转移均可演示。
- 团队明确下一阶段生产化任务。

---

## 8. 15 Day 后的生产化待办

Alpha 版本完成后，不建议马上进入生产。还需要继续补齐：

- 上游 Key 加密存储和密钥轮换。
- 更完整的 OpenAI 协议兼容。
- Function Calling / Tool Calling 透传测试。
- 多模态请求体透传。
- Prometheus 指标。
- Grafana Dashboard。
- Kafka DLQ。
- Billing 幂等与补偿任务。
- 管理后台权限模型。
- K8s 部署。
- 压测报告。
- 安全审计。

---

## 9. 当前 MVP 的价值与后续处理

当前 `day10-sse.go` 不应直接演化为正式代码主干，但它非常有价值。

它已经验证了：

- Go 标准库实现 SSE 代理是可行的。
- `http.Flusher` 可满足实时转发。
- 首包探测可以在写客户端响应前完成。
- 主源首包超时后可以无感切换备用源。
- API Key 粒度 quota 可以通过 Redis 实现。
- 请求审计和 failover 事件可以落 MySQL。

正式项目开始后，建议将它拆解为以下模块：

```text
gateway/
  internal/auth
  internal/ratelimit
  internal/router
  internal/circuitbreaker
  internal/proxy/sse
  internal/billing
  internal/config
  internal/observability
```

`day10-sse.go` 保留为实验样例和回归测试参考，不再继续无限堆功能。

---

## Phase 2：双轨制模型路由与自适应一致性哈希

> Phase 1（§7）完成后，Gateway 的鉴权、限流、路由、熔断、Failover 流水线已可支持单模型路由。  
> Phase 2 的目标是将平台从"1:1 模型转发"升级为 **具名模型 + 能力模型双轨入口**，并引入 **自适应一致性哈希路由** 以最大化上游 Prompt Caching 红利。

---

### 1. 设计动机与场景分析

在真实的企业 MaaS 落地中，上层应用和 Agent 对大模型的需求呈现两极分化：

| 维度 | 高端推理 | 低端/批量任务 |
|---|---|---|
| **使用方** | Planner、核心推理、A/B 实验 | 分类、摘要、改写、标签、知识向量化、IDE 辅助 |
| **模型指定方式** | 显式指定物理模型名（如 `qwen-2.5-72b-instruct`） | 面向能力标签（如 `"coding-standard"`、`"text-budget"`） |
| **路由策略** | 固定映射，不做自动切换 | 平台自主决策流量分配、渠道切换、供应商替换 |
| **缓存亲和性** | 低（Debug 面板每次不同 prompt） | **极高**（Agent 的 system prompt + tools schema 固定且体积庞大） |
| **对故障的容忍度** | 低（需指定模型处理复杂推理） | 高（任何同类模型都可替代） |

传统 Gateway 对这两种场景的模式都是 1:1 转发——模型名匹配 → 查映射 → 转发。这有两个问题：

1. **无法赋能平台运营**：架构组无法在用户无感知的情况下做 FinOps（将高价闭源模型替换为自建集群）
2. **破坏上游 Prompt Caching**：轮询或随机路由导致相同 Agent 的请求散落到不同上游节点，缓存命中率极低

---

### 2. 双轨模型入口设计

#### 2.1 具名模型入口 (Named Models)

**行为**：下游调用者显式指定物理模型名称（如 `"qwen-2.5-72b-instruct"`）。Gateway 执行凭证重写 → 透明转发 → 审计。如渠道不可用，Failover 时仍在映射表中查找下一候选渠道。

**适用**：特权 Key 的开发调试、Agent Planner、平台 Benchmark。

**开放限制**：仅对 Admin 授权的特权 API Key 开放。

#### 2.2 能力模型入口 (Capability Abstractions)

**行为**：下游调用者面向能力标签发起请求（如 `"coding-standard"`）。Gateway 的 Router 从一组物理渠道中按自适应一致性哈希选择最优节点，具体路由坍缩对调用方完全黑箱。

**适用**：分类、摘要、改写、标签提取、知识向量化、常规多轮 Chatbot。

**核心价值**：赋予平台运营方绝对的流量调配权与 FinOps 空间。可在用户零感知的前提下将底层渠道从高价闭源全量切替为高性价比的自建/开源集群。

#### 2.3 数据模型变更

**`model_mapping` 表增加 `model_type` 字段：**

```sql
ALTER TABLE `model_mapping`
  ADD COLUMN `model_type` VARCHAR(16) NOT NULL DEFAULT 'NAMED'
    COMMENT 'NAMED (explicit model) or CAPABILITY (virtual capability label)'
    AFTER `gateway_model_name`;
```

- `NAMED`：`gateway_model_name` 是一个具体的物理模型名，映射到 1-2 个上游渠道（主备）
- `CAPABILITY`：`gateway_model_name` 是一个能力标签，映射到多个上游渠道（>2），Router 用一致性哈希选择目标

**`api_key` 表增加 `model_access_tier` 字段：**

```sql
ALTER TABLE `api_key`
  ADD COLUMN `model_access_tier` VARCHAR(16) NOT NULL DEFAULT 'CAPABILITY_ONLY'
    COMMENT 'NAMED_AND_CAPABILITY (privileged), CAPABILITY_ONLY (standard)'
    AFTER `allowed_models`;
```

Handler 在解析请求后校验：如果请求的 model 是具名模型且 Key 的 tier 是 `CAPABILITY_ONLY`，直接返回 403。

---

### 3. 自适应一致性哈希路由

#### 3.1 问题陈述

在能力模型模式下，一个虚拟标签（如 `"text-budget"`）背后对应 N 个物理渠道。若采用传统加权随机路由，同一个 Agent 的连续请求会随机散落到不同上游节点，**上游 GPU 显存级的 Prompt Caching 完全失效**——每次请求都要重新计算 system prompt 和 tools schema 的 KV cache。

#### 3.2 哈希键提取策略

Gateway 在 Filter 链中，**在路由选择之前**，以零拷贝原则从请求上下文中提取 Hash Key。采用双轨组合策略：

**策略 A — 多维复合租户键（优先）**：

检测 HTTP 头部是否包含多智能体上下文标识（如 `X-Agent-Id`、`X-Session-Id`）。若存在，直接拼接：

```
hashKey = SHA256(tenantId + ":" + agentId + ":" + sessionId)
```

这确保同一租户内同一 Agent 会话的所有请求锚定在同一物理节点。

**策略 B — 静态前缀固化法（回退）**：

若 HTTP 头部无 Agent 上下文，则从请求 Body 中提取 `system` 消息的 `content` 字段和 `tools` 定义的 JSON 字符串，拼接后计算哈希：

```
hashKey = SHA256(truncate(systemPrompt, 4096) + ":" + truncate(toolsJSON, 4096))
```

Agent 的 system prompt 和 tools schema 极其固定且体积庞大（通常 2-8KB），将其作为哈希输入天然实现了相同 Agent 请求的聚合。`truncate` 截断确保哈希计算的 CPU 开销恒定（不随 body 大小线性增长）。

**性能约束**：Body 中提取 system prompt 不能做完整 JSON 解析。使用轻量级字符串扫描——从 `"role":"system"` 开始定位 `"content"` 字段，最多读取 4096 字节即停止。

#### 3.3 哈希环路由算法

```text
┌─────────────────────────────────────────────────┐
│            Consistent Hash Ring                   │
│                                                   │
│   hash(channel-1, vnode-0) ──► ●                  │
│   hash(channel-1, vnode-1) ──► ●                  │
│   hash(channel-1, vnode-2) ──► ●                  │
│                              ...                  │
│   hash(channel-2, vnode-0) ──► ●                  │
│                              ...                  │
│                                                   │
│   hash(key) = H ───────────► clockwise(H) → node  │
└─────────────────────────────────────────────────┘
```

**参数**：

- 每个物理渠道在环上映射 150 个虚拟节点（vnodes），平衡分布
- 哈希函数：FNV-1a（比 SHA-256 快 100 倍，分布均匀性对路由足够）
- 环使用 Sorted Map（`[]ringNode` + `sort.Search`）实现 O(log N) 查找

**路由流程**：

```
1. 计算 hashKey = extractHashKey(request)
2. 计算 hashPoint = fnv1a(hashKey)
3. 环上顺时针查找 >= hashPoint 的第一个虚拟节点
4. 解析虚拟节点 → 物理 channelId
5. 检查 channelId 是否熔断(OPEN) 或 在排除列表中
6. 可用 → 选择该渠道
7. 不可用 → 顺时针步进到下一个虚拟节点（自动完成 failover，无需重算哈希）
```

**顺时针步进的关键价值**：当哈希环上指向的渠道发生 429/504 触发熔断时，Gateway 不需要重算 Hash Key，而是顺着环的方向找到下一个健康的虚拟节点。这保证了：（1）大多数相同 Agent 的请求仍然落在同一个渠道（缓存红利最大化）；（2）仅故障渠道的流量被自动迁移到环上最近的相邻渠道（最小扰动）。

#### 3.4 哈希环的本地化构建

Phase 2 中，每个 Gateway 进程独立构建哈希环——从 Redis 读取 `config:model:mappings:{capabilityName}` 后，按启用的渠道列表本地构建 `ConsistentHashRing`。**不需要跨 Gateway 节点的一致性**——同一 (tenant + agent + session) 组合的请求经过同一哈希函数会映射到同一渠道，无论被哪个 Gateway 进程处理。

---

### 4. Phase 2 实现计划

#### Phase 2.1：数据模型升级（Day 1-2）

```
□ V006 迁移：model_mapping 增加 model_type 字段
□ V007 迁移：api_key 增加 model_access_tier 字段
□ Admin: ModelMapping DTO/Entity 扩展 model_type
□ Admin: ApiKey DTO/Entity 扩展 model_access_tier
□ Admin: ApiKeyAuthCacheService 将 model_access_tier 写入 Redis ApiKeyContext
□ 种子数据更新：增加 CAPABILITY 类型的 model_mapping 示例
```

#### Phase 2.2：Gateway 权限校验 + 模型类型识别（Day 3-4）

```
□ auth/ApiKeyContext 增加 ModelAccessTier 字段
□ Handler: 解析请求后，判断 model 是 NAMED 还是 CAPABILITY：
  - 具名模型：从 model_mapping 查出映射，model_type=NAMED 才允许
  - 能力标签：从 model_mapping 查出映射，model_type=CAPABILITY
  - model_type 不匹配：返回 404 + "model_not_found"
□ Handler: model_type=NAMED 且 Key 的 model_access_tier != NAMED_AND_CAPABILITY → 403
□ Gateway: ApiKeyContext JSON 反序列化增加 model_access_tier 字段
```

#### Phase 2.3：哈希键提取（Day 5-6）

```
□ 新增: gateway/internal/router/hashkey.go
  - func ExtractHashKey(r *http.Request, body []byte) string
  - 策略 A: 检测 X-Agent-Id + X-Session-Id header
  - 策略 B: 从 body []byte 中零拷贝扫描 system prompt + tools
  - 扫描实现: bytes.Index 定位 "system" → 向前找 "content" → 读最多 4096 字节
□ 新增: gateway/internal/router/hashkey_test.go
  - 基于真实 OpenAI/Anthropic body 样本的测试
  - 验证相同 Agent 不同消息内容产生相同 hashKey
  - 验证不同 Agent 产生不同 hashKey
```

#### Phase 2.4：一致性哈希环（Day 7-9）

```
□ 新增: gateway/internal/router/hashring.go
  - 实现 ConsistentHashRing struct
  - Add(channelID, weight, vnodeCount) 
  - Get(hashKey) → channelID（顺时针查找）
  - 内部使用 sort.Search + []ringNode
  - FNV-1a 哈希实现
□ 新增: gateway/internal/router/hashring_test.go
  - 测试节点分布均匀性
  - 测试单节点故障后流量迁移比例
  - 测试相同 key 始终命中同一节点
□ 集成到 Router.Route():
  - 如果 model_type=CAPABILITY → 构建哈希环 → 查环选渠道
  - Router.cache 缓存哈希环（同 model 的环不变）
  - 如果 model_type=NAMED → 走现有加权路由逻辑（不变）
□ Router.Route() 返回结果增加 ModelType 字段供 Proxy 判断
```

#### Phase 2.5：顺时针步进 Failover（Day 10-11）

```
□ HashRing 增加 NextHealthy(startNode, excludedSet, isHealthy) 方法
  - 从 startNode 顺时针遍历环
  - 跳过熔断的渠道和已失败的渠道
  - 遍历一圈未找到健康节点 → 返回错误
□ failoverLoop 中的 resolveRoute:
  - 能力模型：每次 failover 时调用 NextHealthy +1 步进
  - 具名模型：保持现有加权排序 + 逐个 try 逻辑不变
□ 测试：mock 渠道 0 熔断后，哈希环上相邻渠道 1 接收到原属于渠道 0 的流量
```

#### Phase 2.6：Admin 能力模型管理（Day 12-13）

```
□ Admin: 能力模型 CRUD View
  - 创建 Capability 时，关联多个 NAMED 渠道映射
  - 可视化哈希环的渠道分布
  - 调整各个渠道在能力模型中的权重
□ Admin: ApiKey 管理增加 model_access_tier 字段
  - 创建/编辑 Key 时可选 NAMED_AND_CAPABILITY 或 CAPABILITY_ONLY
□ Admin: API Key 列表增加 tier 筛选
```

#### Phase 2.7：联调与压测（Day 14-16）

```
□ 端到端测试：CAPABILITY 模型 → 哈希路由 → 相同请求锚定到同一渠道
□ 压力测试：200 并发 CAPABILITY 请求 → 渠道分布符合权重比例
□ Failover 测试：mock 主渠道熔断 → 顺时针步进到相邻渠道
□ 缓存效果验证：连续 100 次相同 Agent 请求 → 99% 命中同一渠道
□ 性能基准：hash key 提取 + 哈希环查找 P99 < 50μs
```

---

### 5. 关键设计决策

#### 5.1 为什么能力模型用一致性哈希，而不是加权随机？

加权随机在 Prompt Caching 场景中**彻底破坏上游缓存**。一个 Agent 的 system prompt 和 tools schema 通常在 2-8KB，对应的 KV Cache 在上游 GPU 显存中。如果连续请求随机散落到 4 个不同渠道，缓存命中率→0%。一致性哈希以相同 Agent → 相同渠道的确定性路由，将缓存命中率推向接近 100%。

#### 5.2 为什么哈希键用 Header + Body 双重策略，而不是仅用 API Key？

仅用 API Key 做哈希键的问题：一个 API Key 可能被多个 Agent 共享（如同一部门的不同 Agent 应用）。不同 Agent 的 system prompt 完全不同，使用同一物理节点的上游缓存会互相驱逐。将 Agent ID + session 或 system prompt 纳入哈希键，确保 Agent 级别的缓存亲和性。

#### 5.3 为什么不用 Redis 存储哈希环，而是本地构建？

Gateway 进程数通常很少（2-4 个），每个进程独立构建完全一致的内存哈希环——因为都是从同一 Redis key 读取相同的渠道列表。本地构建避免了每次请求都访问 Redis 的开销，哈希环查找是纯内存 O(log N)。渠道配置变更时，本地缓存失效后重建即可。

#### 5.4 顺时针步进 Failover 与传统 Failover Loop 的关系

顺时针步进是**能力模型专属的 Failover 策略**，与传统的 failoverLoop 不冲突：

- 具名模型：UseInitialRoute → streamOnce/syncOnce → fail → resolveRoute 回源 Router 重选（现有逻辑不变）
- 能力模型：hashRing.Get(hashKey) → streamOnce/syncOnce → fail → hashRing.NextHealthy(currentNode) → 顺时针步进

两者的 exclude 列表和 circuit 回调逻辑完全复用。

#### 5.5 能力模型的计费

能力模型的 `billing_event` 中 `model_name` 仍然是 gateway 侧的虚拟能力标签（如 `"text-budget"`），`model_price` 需要新增 (capabilityLabel, channelId) 维度。这样运营方可以精确知道某个能力标签在某个渠道上的单位成本，用 FinOps 数据指导渠道替换决策。

---

### 6. 文件清单

```
新增:
  gateway/internal/router/hashkey.go
  gateway/internal/router/hashkey_test.go
  gateway/internal/router/hashring.go
  gateway/internal/router/hashring_test.go
  docker/mysql/migrations/V006__model_type_column.sql
  docker/mysql/migrations/V007__model_access_tier.sql
  admin/src/main/java/com/arkgateway/admin/gateway/CapabilityCacheService.java

修改:
  gateway/internal/auth/apikey_context.go  (增加 ModelAccessTier)
  gateway/internal/router/router.go        (增加 modelType 判断 + 哈希路由分支)
  gateway/internal/proxy/sse/failover_loop.go (能力模型 Failover 增强)
  gateway/internal/openai/handler.go        (model_type 校验 + tier 校验)
  admin/*                                  (ModelMapping/ApiKey DTO/Entity 扩展)
  admin/gateway/ApiKeyAuthCacheService.java (Redis 缓存增加 tier 字段)
```

---

## 10. 最终结论

本项目的核心价值不是“再做一个 OpenAI 代理”，而是为企业内部提供一个可治理、可审计、可计费、可高可用的大模型统一入口。

最终确认的方向是：

- **Go Gateway 做高性能数据面**：SSE、限流、熔断、路由、事件投递。
- **Java Admin 做控制面**：租户、Key、渠道、策略、余额、配置热推送。
- **Java Billing 做计费面**：Kafka、ConcurrentHashMap 内存聚合（Phase 2 评估 Disruptor）、Redis Lua、账单流水。
- **Redis 做热状态**：限流桶、余额快照、配置缓存、Pub/Sub。
- **MySQL 做事实源**：租户、Key、策略、渠道、账单、审计。
- **Kafka 做解耦**：将 Gateway 热路径与计费系统隔离。

15 天目标不是完成所有生产能力，而是完成一个架构闭环清晰、核心风险已验证、后续可工程化拆分的 Alpha 版本。