# 企业内部 MaaS Gateway 最终方案

> 面向企业和组织内部的大模型 API 统一接入、治理、限流、熔断与计费平台。  
> 本文档是 ArkGateway **Alpha 版本的架构设计与实现说明**：§1–§6 描述目标架构与关键决策；§7 起归纳**当前仓库已落地实现**与生产化待办。历史 MVP 样例见 `ark-gateway/day10-sse.go`。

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

当前支持：

```text
POST /v1/chat/completions
```

已实现：

- 支持 `stream=true` 与非流式请求。
- 支持模型名映射（具名模型 + 能力模型双轨入口）。
- 支持 messages 等基础字段透明透传。

尚未系统性覆盖：Function Calling、Tool Calling、多模态字段的兼容性测试。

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

已在 Gateway 实现：

- SSE 逐行转发与 `http.Flusher` 实时下发。
- 首包探测与首包超时 Failover（切换前不向客户端写响应）。
- 权重路由、Canary 强制路由、熔断状态机与健康探针。
- Failover 事件与请求审计落库。

#### 3.1.5 异步计费

计费不能阻塞 SSE 转发热路径。

要求：

- Gateway 在流结束后生成 BillingEvent 并投递 Kafka。
- Java Billing Engine 消费 Kafka，使用 `ConcurrentHashMap` + 双缓冲 Swap 做内存聚合，按时间窗口与容量触发批量刷新。
- 批量刷新通过 Redis Lua 原子扣减余额 + MySQL 批量写入 `billing_ledger` 与 `request_log`；Kafka offset 在 flush 成功后提交（at-least-once）。
- Gateway SSE 解析 usage 中的 cache hit/miss/write 字段；Billing 按四档单价（含 `V010` 能力模型级定价 fallback）结算。
- Disruptor 保留为吞吐/GC 瓶颈出现时的可选升级路径，当前未引入。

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

限流采用 **两阶段提交（Two-Phase Commit）** 模式，确保 RPM 精确计数、TPM 最终一致：

**Phase 1 — 预扣减（Pre-Deduct，请求进入上游前）：**

- 使用 Redis Lua 原子脚本 `check_and_deduct.lua` 实现多 Gateway 节点共享限流。
- **RPM**：滑动窗口内 ZCARD 计数，未超限则 ZADD `{nowMs}:{randomSuffix}` member。RPM 不需要事后修正（每次请求固定计 1）。
- **TPM 预扣估算（`EstimateRequestTokens`）**：冻结额度 = **预估 Prompt Token + 预估 Output Token**，再写入 Redis 滑动窗口。
  - **Prompt（输入）**：从 `messages[].content` 提取可见文本（支持 string 与 `[{type,text}]` 多段 content），按 UTF-8 字符数粗算 token：`ceil(runes / 3)`（混合中英文场景的轻量启发式，不做完整 tokenizer）。
  - **Output（输出）**：读取请求体 `max_tokens`（兼容 `max_completion_tokens`）；未传时使用 Gateway 默认值 **1024**。
  - **示例**：Prompt 估算 50 + 默认 Output 1024 → Phase 1 预扣 **1074** TPM。
  - Lua 脚本遍历窗口内所有 member，正则提取 `:(\d+)$` 累加 token 值，预扣值 + 窗口累计 ≤ 限制才放行。预占成功后 ZADD `{nowMs}:{randomSuffix}:{estimatedTokens}` member。
- RPM 和 TPM 的 member 都携带同一个 `randomSuffix`，作为两阶段之间的**关联键（correlation key）**。

**Phase 2 — 对账结算（Reconcile，流结束后）：**

- SSE Proxy（或 sync proxy）流结束后，从上游响应的 `usage` 中提取真实的 `total_tokens`。
- 调用 Redis Lua 脚本 `reconcile_tpm.lua`，以 `randomSuffix` 定位 Phase 1 中记录的 TPM member：
  ```
  ZRANGE 遍历 → string.find(member, randomSuffix) → ZREM 旧 member
  → ZADD {nowMs}:{randomSuffix}:{actualTokens}（替换预估值）
  ```
- **Member 不存在时的处理**：如果窗口已滚动（member 已被 `ZREMRANGEBYSCORE` 清理），reconcile 中 `string.find` 无法匹配，返回 0——说明预占记录已过期，无需修正。
- **Failover 场景**：每次上游尝试成功时都替换 member 的 token 值为当次的真实值，最后一次成功的 `total_tokens` 覆盖之前的所有预估值。
- **发生错误时的处理**：如果请求未进入上游（Auth/RateLimit/Balance 拦截），没有 ZADD 记录，不需要 reconcile。如果上游返回了错误但无 `usage` 数据，`total_tokens=0`，reconcile 将 member 值设为 0。

**Reconcile 调用点**：在 `failoverLoop` 的 `attempt` 成功后、`circuit.OnUpstreamSuccess` 之前调用。非流式（sync）和流式（stream）复用同一调用点。

- 超限不访问上游（返回 `429` + `Retry-After`）。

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

消费 Kafka 中的 `BillingEvent`。Gateway 每处理一次 API 调用即异步投递一条 Kafka 消息，Billing Engine **不应对每个 Event 执行单独的 MySQL/Redis 操作**，而应在内存中做聚合后再批量写入。

**实现方式：JDK 内置内存聚合（已实现；Disruptor 为可选升级路径）**

```text
┌──────────────┐     Kafka Topic          ┌─────────────────────────────────┐
│  Go Gateway  │ ──► ark.billing.events ──► │  Java Billing Engine            │
│  (异步投递)   │     每条请求一条消息         │                                  │
└──────────────┘                           │  ┌───────────────────────────┐  │
                                           │  │ Consumer Threads (多分区)   │  │
                                           │  └───────────┬───────────────┘  │
                                           │              │                  │
                                           │              ▼                  │
                                           │  ┌───────────────────────────┐  │
                                           │  │ ConcurrentHashMap          │  │
                                           │  │ <AggregateKey, Acc>        │  │
                                           │  └───────────┬───────────────┘  │
                                           │              │                  │
                                           │              ▼                  │
                                           │  ┌───────────────────────────┐  │
                                           │  │ 双缓冲 Swap                │  │
                                           │  │ active → snapshot          │  │
                                           │  └───────────┬───────────────┘  │
                                           │              │                  │
                                           │              ▼                  │
                                           │  ┌───────────────────────────┐  │
                                           │  │ Batch Flush (异步)          │  │
                                           │  │  1. 查 model_price 缓存    │  │
                                           │  │  2. 计算四档 costUnits     │  │
                                           │  │  3. Redis Lua 批量扣减     │  │
                                           │  │  4. MySQL 批量 INSERT     │  │
                                           │  │  5. Kafka commit offset    │  │
                                           │  └───────────────────────────┘  │
                                           └─────────────────────────────────┘
```

#### 4.5.1 聚合键与累加器

**聚合键（AggregateKey）—— 决定批处理的合并粒度：**

```java
public record AggregateKey(
    long tenantId,
    long apiKeyId,
    String modelName,       // gateway 模型名（可能是能力标签如 "text-budget" 或具名模型如 "gpt-4"）
    long channelId,         // 实际处理请求的上游渠道，用于渠道级定价
    String dateHour         // UTC 小时桶，如 "2026-07-06T14"
) {}
```

`dateHour` 是小时级聚合桶。**不将 `billingScope` 或 `userId` 放入聚合键**——`billingScope` 由 ApiKey 静态绑定，同一 Key 的所有事件必然路由到同一余额池；`userId` 是审计维度而非扣费维度。

**窗口累加器（WindowAccumulator）—— 只存聚合值，不存原始 Events：**

```java
public class WindowAccumulator {
    // ─── token 用量（四维，对应四档定价）───
    private final AtomicLong promptCacheHitTokens   = new AtomicLong(0);
    private final AtomicLong promptCacheMissTokens  = new AtomicLong(0);
    private final AtomicLong promptCacheWriteTokens = new AtomicLong(0);
    private final AtomicLong completionTokens       = new AtomicLong(0);

    // ─── 计数 ───
    private final AtomicLong requestCount = new AtomicLong(0);

    // ─── 事件 ID 集合（用于 Redis Lua 幂等去重）───
    private final Set<String> eventIds = ConcurrentHashMap.newKeySet(64);

    // ─── 最后刷新时间 ───
    private volatile long lastFlushTimeMillis = System.currentTimeMillis();

    public void accumulate(BillingEvent event) {
        promptCacheHitTokens.addAndGet(event.promptCacheHitTokens());
        promptCacheMissTokens.addAndGet(event.promptCacheMissTokens());
        promptCacheWriteTokens.addAndGet(event.promptCacheWriteTokens());
        completionTokens.addAndGet(event.completionTokens());
        requestCount.incrementAndGet();
        eventIds.add(event.eventId());
        lastFlushTimeMillis = System.currentTimeMillis();
    }
}
```

**关键设计**：
- `costUnits` **不在 accumulator 中预计算**——`model_price` 可能在事件到达和批量刷新之间被 Admin 更新。正确的做法是在 flushSnapshot 时统一用最新 `model_price` 计算所有行的 `costUnits`。
- 所有 Consumer Threads 共享**同一个** `ConcurrentHashMap`。`AtomicLong.addAndGet` 是 CPU 级别的 CAS 操作，无需锁。相同 `AggregateKey` 的事件即使被不同线程消费也会原子合并。

#### 4.5.2 双缓冲 Swap 机制

**不能直接在遍历时 `clear()` Map**——遍历期间新事件可能写入不同的 Key，`ConcurrentHashMap` 的弱一致性迭代器可能遗漏这些写入。正确做法是 swap 引用：

```java
public class BillingAggregator {
    // 当前活跃 Map —— Consumer 线程直接写入
    private volatile ConcurrentHashMap<AggregateKey, WindowAccumulator> activeMap
        = new ConcurrentHashMap<>();

    // 刷新：原子替换，然后异步处理快照
    public void flushAll() {
        // 1. 原子交换
        ConcurrentHashMap<AggregateKey, WindowAccumulator> snapshot = activeMap;
        activeMap = new ConcurrentHashMap<>();

        // 2. 异步处理
        executorService.submit(() -> flushSnapshot(snapshot));
    }

    private void flushSnapshot(
        ConcurrentHashMap<AggregateKey, WindowAccumulator> snapshot
    ) {
        if (snapshot.isEmpty()) return;

        // 3. 遍历 snapshot，逐行拍下累加器快照
        List<BatchRow> batch = new ArrayList<>(snapshot.size());
        for (var entry : snapshot.entrySet()) {
            AggregateKey key = entry.getKey();
            WindowAccumulator acc = entry.getValue();
            Snapshot snap = new Snapshot(
                acc.promptCacheHitTokens.getAndSet(0),
                acc.promptCacheMissTokens.getAndSet(0),
                acc.promptCacheWriteTokens.getAndSet(0),
                acc.completionTokens.getAndSet(0),
                acc.requestCount.getAndSet(0),
                Set.copyOf(acc.eventIds)
            );

            // 4. 查 model_price 缓存 → 计算 costUnits（四档定价）
            long costUnits = computeCost(key.modelName(), key.channelId(), snap);

            batch.add(new BatchRow(key, snap, costUnits));
        }

        // 5. 批量 Redis Lua 扣减
        List<Long> results = batchRedisDeduct(batch);

        // 6. 只有成功的行写入 MySQL（幂等跳过的行不写）
        List<BatchRow> succeeded = filterSucceeded(batch, results);
        batchInsertLedgers(succeeded);

        // 7. 提交 Kafka offset（at-least-once）
        kafkaConsumer.commitSync();
    }
}
```

swap 后 `activeMap` 是一个全新的空 Map，新的 Kafka 事件不会影响 snapshot 的遍历。

#### 4.5.3 刷新触发策略（满足任一即触发）

1. **时间触发**（保障低峰期账单延迟可控）：独立线程每 1 秒检查，发现任意 accumulator 距离上次刷新超过 5 秒即触发。
2. **容量触发**（控制内存使用）：`activeMap.size()` 累积的聚合 Key 数量超过 1000 个。
3. **积压触发**（高峰期保护）：未处理事件总数（`AtomicLong` 计数器，每次 `accumulate()` 递增）超过 10000 个。

#### 4.5.4 多档定价计算

```java
private long computeCost(String modelName, long channelId, Snapshot snap) {
    // 从 Redis 缓存获取 (modelName, channelId) 的最新定价
    ModelPrice price = priceCache.get(modelName, channelId);

    long cost = 0;
    cost += snap.cacheHitTokens()   * price.promptPriceCacheHitPer1m()   / 1_000_000L;
    cost += snap.cacheMissTokens()  * price.promptPricePer1m()           / 1_000_000L;
    cost += snap.cacheWriteTokens() * price.promptPriceCacheWritePer1m() / 1_000_000L;
    cost += snap.completionTokens() * price.completionPricePer1m()       / 1_000_000L;
    return cost;
}
```

定价在 **flush 时查询 Redis 最新缓存**，而非在 Kafka 消费时。Admin 可在事件投递和 flush 之间修改 `model_price`，Billing Engine 始终使用 flush 时的最新价格——内部结算价格实时生效，不需要通知 Gateway。

#### 4.5.5 批量 Redis Lua 原子扣减

一条 Lua 脚本处理一个批次（多条 BatchRow）。每 4 个 ARGV 为一组：`{entityType, entityId, amount, eventId}`。

```lua
-- batch_deduct.lua
local idx = 1
while idx <= #ARGV do
    local entityType = ARGV[idx]
    local entityId   = tonumber(ARGV[idx + 1])
    local amount     = tonumber(ARGV[idx + 2])
    local eventId    = ARGV[idx + 3]

    -- 幂等键：balance:power:{entityType}:{entityId}:{eventId}
    local powerKey = "balance:power:" .. entityType .. ":" .. entityId .. ":" .. eventId

    if redis.call('EXISTS', powerKey) == 0 then
        local balanceKey = "balance:" .. entityType .. ":" .. entityId
        local current = tonumber(redis.call('GET', balanceKey) or "0")
        local after = current - amount
        redis.call('SET', balanceKey, after)
        -- 幂等标记 TTL 7 天，覆盖 Kafka 最大重放窗口
        redis.call('SETEX', powerKey, 604800, "1")
        results[idx] = {1, after}
    else
        results[idx] = {0, 0}  -- already processed, skip
    end
    idx = idx + 4
end
return results
```

**幂等键 `balance:power:{entityType}:{entityId}:{eventId}`** 阻止 Kafka 重放导致的重复扣费。TTL 7 天自动过期，无需定时清理。Kafka offset 在 Redis Lua 扣减和 MySQL 账本**都成功写入后**才提交——at-least-once delivery + idempotent processing。

#### 4.5.6 批量 MySQL 写入

```java
private void batchInsertLedgers(List<BatchRow> succeeded) {
    List<BillingLedger> ledgers = succeeded.stream()
        .map(row -> toLedger(row))  // ledger_type = "AGGREGATE"
        .toList();
    billingLedgerMapper.insert(ledgers);  // 单条 SQL 多行 INSERT
}
```

- `ledger_type = "AGGREGATE"`（聚合型，非逐事件型）
- `ledger_no` 唯一流水号防止重复 INSERT
- `date_hour` = AggregateKey.dateHour（UTC 小时桶）

#### 4.5.7 优雅关闭

```java
@PreDestroy
public void shutdown() {
    kafkaConsumer.pause();           // 停消费
    flushAll();                      // flush 剩余数据
    executor.awaitTermination(30s);  // 等待异步 flush 完成
    kafkaConsumer.commitSync();      // 最后提交 offset
    kafkaConsumer.close();
}
```

#### 4.5.8 整体数据流总结

```
Gateway → Kafka Topic (每条请求一条消息, no partition key)
  │
  ▼ Consumer Threads 消费
  │  聚合键: (tenantId, apiKeyId, modelName, channelId, dateHour)
  │  累加器: AtomicLong CAS 原子合并 (共享 ConcurrentHashMap)
  │
  ▼ 触发条件 → Double Buffer Swap → 异步 flush
  │  1. 查 model_price Redis 缓存 → 四档定价计算 costUnits
  │  2. 构造 BatchRow 列表
  │  3. Redis Lua batch_deduct → 幂等键防重扣
  │  4. MySQL batch INSERT billing_ledger
  │  5. Kafka commit offset
  │
  ▼ 可选升级（当前未采用）
    若 GC/吞吐成为瓶颈 → Disruptor RingBuffer + 对象池
    聚合逻辑和刷新机制不变，仅替换缓冲中间件
```

#### 4.5.9 与其他服务的协作

| 数据依赖 | 来源 | 读取方式 |
|---|---|---|
| `(modelName, channelId)` → 四档单价 | Admin `model_price` 表 | Redis `config:model:price:{name}:{channelId}` |
| `(entityType, entityId)` → 当前余额 | Admin `balance` 表 | Redis `balance:{entityType}:{entityId}` |
| `BillingEvent` 流 | Go Gateway | Kafka `ark.billing.events` topic |
| idle 扣费后余额快照 | Billing Engine | 写回 Redis `balance:{entityType}:{entityId}` |
| 扣费流水持久化 | Billing Engine | 批量 INSERT `billing_ledger` |
| 请求审计日志 | Billing Engine | 批量 INSERT `request_log`（字段来自 BillingEvent） |

---

## 5. 数据设计概要

### 5.1 核心实体

- `tenants`、`departments`、`users`：租户与组织用户。
- `api_keys`：Gateway Key；含 `billing_scope`、`model_access_tier`、策略组外键。
- `api_key_rate_limit`：Key 级限流内联字段（可与策略组叠加/覆盖）。
- `rate_limit_policy`、`model_access_policy`：可复用策略组模板。
- `balances`：余额账本（`(entity_type, entity_id)`）；**运行时以 Redis 为准**，Admin 查询/充值同步 Redis。
- `channels`、`channel_api_key`：上游渠道与加密凭据。
- `model_mapping`：路由映射；含 `model_type`（`NAMED` / `CAPABILITY`）。
- `model_price`：四档内部结算单价；`channel_id` 可 NULL（能力模型级定价，`V010`）。
- `request_logs`、`failover_events`：审计与降级事件。
- `billing_ledger`：扣费流水（含 cache 分档 token 字段，`V009`）。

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

熔断状态当前存放在 Gateway 进程内存；多副本间暂不强制共享。如需跨节点一致，可将状态摘要写入 Redis `circuit:channel:{channelId}`。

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

### 6.5 中途断流不作为 Alpha 无感续写目标

文档中提到中途断流后从断点续写，但这在真实 LLM SSE 中风险很高：

- 已输出内容不可回滚。
- 上游不一定支持相同 request 的续传。
- 新上游可能生成不同后续内容。
- Function Calling / Tool Calling 中途切换可能破坏协议一致性。

因此 Alpha 版本约定：

- 只保证「首包前无感 Failover」。
- 中途断流记录错误并关闭流。
- 不支持中途断点续写（特殊协议续传留作生产化研究项）。

---

## 7. 当前实现状态（Alpha）

Alpha 版本已完成：**Go Gateway 数据面 + Java Control Admin + Java Billing Engine + Vue Admin Console**，控制面 / 数据面 / 计费面边界与 §4 设计一致。

### 7.1 仓库结构

```text
gateway/          Go 数据面（SSE 代理、鉴权、限流、路由、熔断、Kafka 投递）
admin/            Java 控制面（租户/Key/渠道/策略/定价/配置热推送）
billing/          Java 计费面（Kafka 消费、内存聚合、Redis Lua 扣费、流水落库）
admin-console/    Vue 管理前端（JWT 登录、CRUD、Lookup 下拉组件）
docker/           Compose + Flyway 风格 SQL 迁移（V002–V010）
ark-gateway/      方案文档与 day10-sse.go 历史样例
```

### 7.2 Go Gateway 数据面

| 能力 | 实现位置 | 说明 |
|------|----------|------|
| OpenAI 入口 | `gateway/internal/openai/handler.go` | `POST /v1/chat/completions`；流式/非流式 |
| API Key 鉴权 | `gateway/internal/auth/` | 本地 `sync.Map` + Redis `auth:apikey:{hash}` 回源 |
| RPM/TPM/日额度 | `gateway/internal/ratelimit/` | Redis Lua 两阶段 TPM（`check_and_deduct.lua` / `reconcile_tpm.lua`） |
| 余额预检 | `gateway/internal/balance/` | 读 Redis `balance:{entityType}:{entityId}` |
| 渠道路由 | `gateway/internal/router/` | 权重、Canary、`model_type` 分支、一致性哈希环 |
| 模型权限 | `gateway/internal/router/model_access.go` | `model_access_tier` + allowed/denied 模型 |
| 哈希键/哈希环 | `gateway/internal/router/hashkey.go`, `hashring.go` | Header 优先 + Body system/tools 回退；FNV-1a 环 |
| 熔断 | `gateway/internal/circuitbreaker/` | CLOSED/OPEN/HAL_OPEN；进程内状态 |
| SSE 代理 | `gateway/internal/proxy/sse/` | 行级转发、首包 Failover、usage 解析、异步 BillingEvent |
| 计费投递 | `gateway/internal/billing/` | Kafka Producer；不阻塞 flush 路径 |
| 配置热更新 | `gateway/internal/config/` | Redis Pub/Sub `config:bump` → 清本地缓存 |
| pprof | `gateway/internal/profiling/` | `GATEWAY_PPROF_ADDR` 独立端口 |
| 压测工具 | `gateway/cmd/perftest`, `sse-loadtest`, `pprof-capture` | mock 微基准 + 真实 SSE 压测 + profile 采集 |

**热路径顺序（已实现）：** Auth → RateLimit → BalancePrecheck → Router/Canary → CircuitBreaker → SSE Proxy → Async BillingEvent

### 7.3 Java Control Admin

REST 控制器覆盖：租户、部门、用户、Admin 用户、Gateway Key、渠道、渠道 Key、模型映射、模型定价、限流策略、模型访问策略、能力模型、租户/用户余额、**Lookup 下拉**（`/api/lookups/*`）。

关键实现：

- `ApiKeyAuthCacheService`：策略组展开 → 写入 Redis `auth:apikey:{hash}`；Key/策略变更后 bump `config:version` 并 Pub/Sub。
- `BalanceServiceImpl`：**余额查询与充值以 Redis 为准**；MySQL 为账本事实源。
- `CapabilityModelServiceImpl`：能力模型 CRUD、哈希环分布可视化数据。
- `LookupService`：租户/渠道/用户/部门/策略/Key 选项列表，供 Admin Console 下拉选择。

### 7.4 Java Billing Engine

| 模块 | 路径 | 说明 |
|------|------|------|
| Kafka 消费 | `billing/.../kafka/BillingEventConsumer.java` | 消费 `ark.billing.events` |
| 内存聚合 | `billing/.../aggregate/BillingAggregator.java` | ConcurrentHashMap + 双缓冲 Swap |
| 刷新调度 | `BillingFlushScheduler`, `BillingFlushService` | 时间/容量触发 batch flush |
| 定价 | `CostCalculator`, `ModelPriceCache` | 四档单价；`(model, channelId)` 优先，**channelId 为空时模型级 fallback（V010）** |
| Redis 扣费 | `BatchBalanceDeductor` + `batch_deduct.lua` | 幂等键防重扣 |
| 请求审计 | `RequestLogBuffer`, `RequestLogWriter` | 与 ledger flush 同周期批量 INSERT `request_log` |
| 流水 | `BillingLedgerWriter` | 批量 INSERT `billing_ledger`（含 cache 分档 token） |

### 7.5 Admin Console（Vue）

已实现页面：租户、租户详情（Key 创建/列表/充值）、用户、部门、渠道、渠道 Key、模型映射、模型定价、限流策略、模型访问策略、能力模型、Admin 用户。

Lookup 组件（避免手填 ID）：`TenantSelect`、`ChannelSelect`、`UserSelect`、`DepartmentSelect`、`ApiKeySelect`（`admin-console/src/components/lookup/`）。

### 7.6 数据库迁移摘要

| 迁移 | 内容 |
|------|------|
| V002 | 用户级余额 `billing_scope` |
| V003 | 渠道上游 Key 加密存储 |
| V004 | 模型定价 cache 分档字段 |
| V005 | 定价 `(model_name, channel_id)` 粒度 |
| V006 | 策略组表 + `api_key` 外键 |
| V007 | `model_type`、`model_access_tier`、能力模型种子 |
| V008 | `model_access_tier` 长度扩展 |
| V009 | `billing_ledger` cache token 列 |
| V010 | `model_price.channel_id` 可 NULL（能力模型级定价） |

---

## 8. 策略组抽象（已实现）

早期扁平 Key 模型将限流与模型权限内联在 `api_key` 上，运维难以批量变更。已通过 **策略与凭据解耦** 落地（迁移 `V006`）。

### 8.1 设计原则

- 策略是独立实体（`rate_limit_policy`、`model_access_policy`），Key 通过外键引用。
- **展开发生在 Admin 冷路径**：`ApiKeyAuthCacheService` 将策略组字段合并进 Redis `ApiKeyContext` JSON。
- **Gateway 热路径不感知策略组**：仍读内联 `rate_limit_policy` / `allowed_models` 字段。
- Key 级内联字段可覆盖策略组中对应 NULL 项；策略组被禁用时回退 Key 内联值。

### 8.2 生效优先级

**限流：** 策略组模板 → Key 内联覆盖（非 NULL 字段优先）。

**模型访问：** 策略组 `allowed_models` → 减去 `denied_models` → 策略组为 NULL 时回退 Key 内联 `allowed_models`。

### 8.3 策略变更传播

Admin 更新策略组 → 查询引用该策略的所有 Key → 逐条重建 Redis 缓存 → `INCR config:version` → Pub/Sub 通知 Gateway 失效本地缓存。

---

## 9. 双轨模型路由与一致性哈希（已实现）

将平台从 1:1 模型转发升级为 **具名模型（NAMED）+ 能力模型（CAPABILITY）** 双轨入口，能力模型侧用 **一致性哈希** 提升上游 Prompt Caching 命中率（迁移 `V007`）。

### 9.1 双轨入口

| 类型 | 调用方式 | 路由行为 | Key 要求 |
|------|----------|----------|----------|
| NAMED | 显式物理模型名 | 权重/主备 Failover（现有逻辑） | `model_access_tier = NAMED_AND_CAPABILITY` |
| CAPABILITY | 能力标签（如 `text-budget`） | 一致性哈希选渠道；熔断时顺时针步进 | 默认 `CAPABILITY_ONLY` 即可 |

Handler 校验：`model_type` 与请求模型不匹配 → 404；具名模型 + 非特权 tier → 403。

### 9.2 哈希键与哈希环

- **策略 A（优先）：** `X-Agent-Id` + `X-Session-Id` → `SHA256(tenantId:agentId:sessionId)`
- **策略 B（回退）：** Body 轻量扫描 `system` content + `tools` JSON（各截断 4096 字节）→ SHA256
- **哈希环：** 每渠道 150 vnodes，FNV-1a，本地 `ConsistentHashRing`（配置变更后重建缓存）

Failover：能力模型在 `hashRing.NextHealthy` 顺时针步进；具名模型仍走 `failoverLoop` + Router 重选。

### 9.3 关键设计决策

1. **能力模型用一致性哈希而非加权随机** — 避免 Agent 请求散落导致上游 KV Cache 失效。
2. **哈希键含 Agent/Session 或 system prompt** — 避免同 Key 多 Agent 互相驱逐缓存。
3. **哈希环本地构建** — 从 Redis 读同一渠道列表，O(log N) 内存查找，无 per-request Redis。
4. **计费 model_name** — 能力模型仍记虚拟标签；定价按 `(capabilityLabel, channelId)` 或模型级 fallback（V010）。

### 9.4 压测工具链

| 工具 | 路径 | 用途 |
|------|------|------|
| 离线 mock 压测 | `gateway/cmd/perftest` | SSE 并发、Failover、路由分布、哈希微基准 |
| 真实 SSE 压测 | `gateway/cmd/sse-loadtest` | 对运行中 Gateway 发起流式请求 |
| pprof 采集 | `gateway/cmd/pprof-capture` | 压测期间采集 CPU / heap / goroutine |
| pprof 服务 | `GATEWAY_PPROF_ADDR` | 推荐 `127.0.0.1:6061`（避开 6060 被其他进程占用） |

**推荐流程：**

```powershell
$env:GATEWAY_PPROF_ADDR="127.0.0.1:6061"
go run ./cmd/gateway

curl http://127.0.0.1:6061/debug/pprof/cmdline   # 应含 gateway.exe

$env:GATEWAY_API_KEY="sk-..."
go run ./cmd/pprof-capture `
  -pprof http://127.0.0.1:6061 `
  -gateway http://127.0.0.1:8080 `
  -concurrency 300 -cpu-seconds 30 `
  -body-file ./cmd/sse-loadtest/example_request.json `
  -out ./profiles

go tool pprof -top ./profiles/cpu.prof
go tool pprof -http=:18081 ./profiles/cpu.prof
```

### 9.5 压测基准（2026-07-07，Windows 开发机，真实上游）

请求体：`chat-premium` 流式、`max_tokens=2048`（`gateway/cmd/sse-loadtest/example_request.json`）。

| 场景 | 并发 | 地址 | 成功率 | TTFB p50 | 整流 p50 | 说明 |
|------|------|------|--------|----------|----------|------|
| 真实上游长回答 | 20 | `localhost:8080` | 100% | 607ms | 17.0s | IPv6 建连风险 |
| 瞬时 burst | 280 | `localhost:8080` | 88.9% | — | — | 31× TCP refused（IPv6 `[::1]`） |
| 真实上游 | 300 | `127.0.0.1:8080` | 100% | 647ms | 12.6s | 首次 300 并发通过 |
| **真实上游 + pprof** | **300** | **`127.0.0.1:8080`** | **100%** | **325ms** | **10.4s** | **有效 `gateway.exe` profile** |
| mock 微基准 | — | 进程内 | — | — | — | hash key + 环 avg < 50µs |

**结论：**

1. Gateway 在 **300 路并发真实 SSE** 下可稳定转发（`127.0.0.1`、100% 成功）。
2. TTFB/整流延迟主要由 **上游 LLM 与网络 I/O** 决定，非 Gateway 本地计算瓶颈。
3. Windows 压测应使用 **`127.0.0.1`**；瞬时零 ramp-up 会触发 listen backlog 上限（约 270–280）。
4. CPU 热点在 `sse.forwardRemainingLines` + Flush + 系统调用；鉴权 Redis 占比极低；Billing 异步不在 flush 路径。

**Heap 观察：** bufio 占 inuse 主体；burst 下 Redis `dialConn` 较多——生产化可调连接池。

**pprof 注意：** 6060 若被 cpolar 占用会得到空 profile；goroutine 快照需在压测进行中采集。

### 9.6 压测与联调待补项

- [ ] 压测高峰期 goroutine 快照（压测进行中 curl goroutine）
- [ ] `sse-loadtest` 阶梯 ramp-up 报告
- [ ] Billing 全链路压测（Kafka + 聚合 + Redis 扣费闭环）

---

## Phase 3：可观测性平台（用量统计 · 请求日志 · 计费大盘 · BI Agent 数据源）

> 背景：Phase 1 + Phase 2 的 Gateway、Admin、Billing 三服务已完成核心闭环，但管理员无法在 Admin 控制台查看任何运行时数据——所有用量统计、成本归集、缓存命中率分析、请求日志、failover 事件都沉淀在 MySQL 中但无查询接口。

### 1. 数据源盘点（已就绪，无需新增采集）

| 表 | 当前状态 | 可查询维度 |
|---|---|---|
| `billing_ledger` | Billing Engine 批量写入，AGGREGATE 型小时级聚合 | 按 tenant/api_key/model/channel/date_hour 的费用、token 用量、缓存命中率、请求次数 |
| `request_log` | **Billing Engine** 消费 Kafka BillingEvent 后批量写入（**严禁 Go Gateway 直写**） | 按 tenant/api_key/model/channel/status 的 TTFB、duration、tokens、HTTP status |
| `failover_event` | Gateway failoverLoop 写入 | 按 channel/trigger_reason 的故障切换次数、成功率、耗时 |
| `billing_event` | Billing Engine 归档 | 事件级幂等记录，用于对账排查 |
| `balance` | Admin 充值/扣费维护 | 当前余额快照 |

**关键优势**：Gateway 已在 BillingEvent 中携带请求审计字段并投递 Kafka；Billing Engine 批量写入 `billing_ledger` 与 `request_log`。Phase 3 Admin 侧只需把已有 MySQL 数据暴露为查询 API。

### 2. Admin 查询 API 设计（控制面板数据源）

#### 2.1 用量统计 `/api/stats/*`

**按维度的 token 消耗与费用汇总**，直接查询 `billing_ledger` 聚合数据。

```
GET /api/stats/tenants/{tenantId}/usage
      ?start=2026-07-01&end=2026-07-07&group_by={api_key,user,department,model,channel,date}
  → [
      { "dimension_key": "deepseek-chat",    "totalTokens": 8920000,  "costCny": 89.20,  "requests": 4500 },
      { "dimension_key": "text-budget",      "totalTokens": 4500000,  "costCny": 4.50,   "requests": 12000 }
    ]
```

- `group_by=user`：`billing_ledger.api_key_id → api_key.user_id → user.display_name`
- `group_by=department`：继续 `user.department_id → department.name`
- `group_by=model`：直接聚合 `model_name`（能力标签或具名模型名）
- `group_by=channel`：直接聚合 `channel_id`→channel.name
- `group_by=date`：按天汇总（多天时默认行为；`group_by=hour` 则按 `date_hour`）

**实现技术**：MyBatis Mapper 写聚合 SQL（`GROUP BY dimension, SUM(total_tokens), SUM(cost_units)`），在 Admin 内存层 JOIN `api_key`、`user`、`department` 补上显示名称。这是最简便的实现——不需要上 OLAP。

#### 2.2 缓存命中率分析 `/api/stats/*/cache-hit-rate`

```
GET /api/stats/tenants/{tenantId}/cache-hit-rate
      ?start=2026-07-01&end=2026-07-07&group_by={model,user,department}
  → [
      { "model": "coding-standard", "cacheHitPct": 72.3, "totalPromptTokens": 5000000, "cacheHitTokens": 3615000 },
      { "model": "text-budget",     "cacheHitPct": 8.1,  "totalPromptTokens": 12000000, "cacheHitTokens": 972000 }
    ]
```

**计算公式**：
```
cacheHitPct = prompt_cache_hit_tokens / (prompt_cache_hit + prompt_cache_miss + prompt_cache_write) × 100%
```

缓存命中率是企业 Prompt 工程的 KPI——命中率低的部门和模型可定向优化 prompt（长 system prompt + 固定 tools schema）。

#### 2.3 请求日志查询 `/api/request-logs`

```
GET /api/request-logs
      ?tenant_id=1&api_key_id=5&model=gpt-4&status=200
      &start=2026-07-01T00:00:00&end=2026-07-07T23:59:59
      &page=1&page_size=20
  → PageResult<RequestLogResponse>

GET /api/request-logs/{trace_id}
  → 单条请求完整详情（含 TTFB、duration、failover 标志）
```

**字段对照**：

| `request_log` 列 | 返回字段 | 说明 |
|---|---|---|
| `trace_id` | traceId | Gateway 生成的 UUID |
| `api_key_id` + JOIN | apiKeyId, apiKeyPrefix | 脱敏 |
| `model_name` | modelName |  |
| `channel_id` + JOIN | channelId, channelName |  |
| `upstream_provider` | provider | bailian/openai/deepseek |
| `stream` | streaming | true/false |
| `failover` | failover | 是否触发故障转移 |
| `prompt_tokens`, `completion_tokens`, `total_tokens` | tokens |  |
| `http_status` | httpStatus | |
| `error_code` | errorCode | |
| `ttfb_ms` | ttfbMs | |
| `duration_ms` | durationMs | |
| `created_at` | createdAt | |

**时间字段索引**：`request_log` 现有 `idx_request_log_tenant_created`、`idx_request_log_api_key_created` 等，查询效率已有保障。

#### 2.4 故障转移事件 `/api/failover-events`

```
GET /api/failover-events
      ?primary_channel_id=1&trigger_reason=first_chunk_timeout
      &start=2026-07-01&end=2026-07-07&page=1&page_size=20
  → PageResult<FailoverEventResponse>

GET /api/failover-events/summary
      ?start=2026-07-01&end=2026-07-07
  → [
      { "channelId": 1, "channelName": "百炼主渠道", "failoverCount": 23, "successRate": 0.91, "avgFailoverTtfbMs": 850 },
      { "channelId": 2, "channelName": "DeepSeek备用", "failoverCount": 2, "successRate": 1.0, "avgFailoverTtfbMs": 620 }
    ]
```

#### 2.5 计费大盘 `/api/billing/summary`

一条 `GET` 返回管理后台首页所需的核心指标：

```
GET /api/billing/summary?tenant_id=1&start=2026-07-01&end=2026-07-07
  → {
      "totalCostCny": 1247.53,
      "totalTokens": 89200000,
      "totalRequests": 14503,
      "activeKeys": 87,
      "topModels": [
        {"modelName": "gpt-4",      "costCny": 782.30, "sharePct": 62.7},
        {"modelName": "deepseek-chat", "costCny": 465.23, "sharePct": 37.3}
      ],
      "topUsers": [
        {"userId": 42, "displayName": "赵六", "costCny": 415.20, "sharePct": 33.3},
        ...
      ],
      "dailyCostTrend": [
        {"date": "2026-07-01", "costCny": 178.22, "tokens": 12700000},
        ...
      ]
    }
```

#### 2.6 权限控制

| 接口 | SUPER_ADMIN | TENANT_ADMIN |
|---|---|---|
| `GET /api/stats/*` | 查任意租户 | 仅限自身租户 |
| `GET /api/request-logs` | 查任意租户 | 仅限自身租户 |
| `GET /api/failover-events` | 全部 | ❌ 403 |
| `GET /api/billing/summary` | 查任意租户 | 仅限自身租户 |

### 3. 实现计划（6 天）

#### Day 1-2：Admin 查询 API

```
□ 新增: controller/StatsController (5 个 GET 端点)
□ 新增: controller/RequestLogController (list + detail)
□ 新增: controller/FailoverEventController (list + summary)
□ 新增: controller/BillingSummaryController (GET summary)
□ 新增: service/StatsService + impl（SQL 聚合查询）
□ 新增: service/RequestLogService + impl
□ 新增: service/FailoverEventService + impl
□ 新增: service/BillingSummaryService + impl
□ 新增: dto/stats/* (UsageResponse, CacheHitRateResponse)
□ 新增: dto/requestlog/RequestLogResponse
□ 新增: dto/failover/FailoverEventResponse, FailoverSummaryResponse
□ 新增: dto/billing/BillingSummaryResponse
□ 新增: mapper 中自定义聚合 SQL（MyBatis XML 或注解 SQL）
```

#### Day 3-4：缓存命中率专项

```
□ 新增: CacheHitRateService + impl
  - 按 model/user/department 计算 cacheHitPct
  - SQL: SELECT model_name, SUM(prompt_cache_hit_tokens) / SUM(total_prompt_tokens)
□ 新增: controller/CacheHitRateController
  - GET /api/stats/{tenantId}/cache-hit-rate?group_by=model
□ Admin DTO 扩展: UsageResponse 增加 cacheHitRate 字段
```

#### Day 5：BI Agent Tool 层对接

```
□ Admin MCP Server（独立轻量服务，Go/Node.js）
  - 包装上述 REST API 为 MCP Tools
  - 与 AGENT_INTEGRATION_PLAN.md §2 的 Tool 设计对齐:
    • query_cost_breakdown
    • query_usage_trend
    • query_budget_status
    • detect_anomalies（基于 failover_event + request_log 统计）
```

#### Day 6：集成测试

```
□ Admin API 集成测试：mock billing_ledger 数据 → 验证聚合结果
□ BI Agent 对话测试：自然语言查询 → MCP Tool 调用 → 返回正确数据
□ 权限测试：TENANT_ADMIN 不能跨租户查 stats
```

### 4. 关键设计决策

**为什么不用 OLAP（ClickHouse/Doris）？**

当前数据量在 Phase 1 远达不到 OLAP 的阈值——`billing_ledger` 每天几千行聚合记录，`request_log` 每天几万行。MySQL 的复合索引 + 小时级分区对 Phase 3 的查询完全够用。OLAP 和 Grafana 是生产化待办（已经列在 §10）。

**为什么不动 Gateway——全在 Admin 侧？**

Gateway 只负责在 BillingEvent 中携带审计字段并投递 Kafka，**不在热路径上写 MySQL，也不做聚合查询**。Phase 3 的查询 API 全在 Admin 侧——纯 MySQL SQL 查询，不影响 Gateway 的 SSE 吞吐。

**为什么缓存命中率是单独的 API 而不是 embedding 到通用 stats 中？**

缓存命中率需要 `prompt_cache_hit/miss/write` 三列的特殊聚合，与通用 `SUM(total_tokens) + SUM(cost_units)` 的逻辑不同。分开处理比 mix 在一个通用接口中更清晰。Billing Engine 已经在 `billing_ledger` 中单独记录了这些列，查询端无需额外计算。

### 5. 与现有系统的衔接

| Phase 3 组件 | 数据来源 | 说明 |
|---|---|---|
| StatsController | `billing_ledger` 聚合 | Admin 直接查 MySQL，Billing 已写入 |
| RequestLogController | `request_log` 表 | Billing Engine 从 Kafka BillingEvent 批量写入 |
| FailoverEventController | `failover_event` 表 | Gateway failoverLoop 已写入 |
| CacheHitRateService | `billing_ledger.prompt_cache_hit/miss/write_tokens` | Billing 已写入四维 token |
| BillingSummaryService | `billing_ledger` + `request_log` + `api_keys` | 跨表关联聚合 |
| BI Agent MCP Server | Admin REST API → MCP Tools | AGENT_INTEGRATION_PLAN.md §2 定义的 Tool 集 |

---

## 10. 生产化待办

Alpha 可演示、可压测，**不建议直接上生产**。待补齐项：

- 上游 Key 加密存储轮换与 KMS 集成加固。
- OpenAI 协议完整兼容（Function Calling / Tool Calling / 多模态）与回归套件。
- Prometheus 指标 + Grafana Dashboard。
- Kafka DLQ 与 Billing 补偿/对账任务。
- 管理后台细粒度 RBAC（当前 SUPER_ADMIN / TENANT_ADMIN）。
- K8s 部署清单与健康检查。
- 安全审计与渗透测试。
- Redis 连接池调优（降低 burst `dialConn`）。
- SSE 阶梯 ramp-up 压测与 goroutine 峰值归档。

---

## 11. 历史参考：day10-sse.go

`ark-gateway/day10-sse.go` 是早期 MVP 实验样例，已验证 SSE 代理、首包 Failover、Redis quota 等可行性。**正式实现已迁入 `gateway/` 各 internal 包**，样例仅作回归参考，不再扩展功能。

```text
gateway/internal/auth | ratelimit | router | circuitbreaker
gateway/internal/proxy/sse | billing | config | observability
```

---

## 12. 最终结论

本项目的核心价值不是“再做一个 OpenAI 代理”，而是为企业内部提供一个可治理、可审计、可计费、可高可用的大模型统一入口。

最终确认的方向是：

- **Go Gateway 做高性能数据面**：SSE、限流、熔断、路由、事件投递。
- **Java Admin 做控制面**：租户、Key、渠道、策略、余额、配置热推送。
- **Java Billing 做计费面**：Kafka、ConcurrentHashMap 双缓冲聚合、Redis Lua、四档 cache-aware 账单流水。
- **Redis 做热状态**：限流桶、余额快照、配置缓存、Pub/Sub。
- **MySQL 做事实源**：租户、Key、策略、渠道、账单、审计。
- **Kafka 做解耦**：将 Gateway 热路径与计费系统隔离。

Alpha 版本已完成架构闭环与核心风险验证；后续工作聚焦 §10 生产化待办。