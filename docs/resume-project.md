# 简历项目简介 — ArkGateway

以下提供几种不同风格和侧重点的简历写法，按目标岗位选用。

---

## 通用版（适合大多数后端岗位）

> **企业级 MaaS 网关（ArkGateway）** — 核心开发者
> *Go 1.24 / Java 21 + Spring Boot 3 / Redis 7 / Kafka / MySQL 8 / Docker*
>
> 面向企业内部的大模型 API 统一治理平台，员工与业务系统通过网关分配的 API Key 调用上游 LLM，平台统一完成鉴权、限流、路由、熔断、异步计费与审计。三平面分离微服务架构，支持 OpenAI 兼容的 SSE 流式与非流式代理。压测验证 300 路并发真实 SSE 下 100% 成功率，TTFB 主要由上游 LLM 决定（p50 ≈ 325ms），堆内存仅 ~48MB 且 45% 为 bufio I/O 缓冲，CPU 热点集中在 `forwardRemainingLines` + Flush 系统调用而非业务逻辑，流结束后 goroutine 仅 19 个常驻无泄漏。
>
> - **过滤器链架构（责任链模式）**：Go 数据面以责任链模式按固定顺序组装鉴权、限流、余额预检、路由、熔断、代理、计费七个处理阶段，每步失败即中断返回对应错误码；流式与非流式请求以函数类型注入不同执行策略，共用同一套 failover 重试循环
> - **高可用路由与各渠道独立熔断**：基于一致性哈希环（FNV-1a + 虚拟节点 + 权重缩放，微基准平均 < 50µs）实现多渠道路由与 Agent/Session 级会话亲和性；各渠道独立熔断状态机，在未向客户端发送任何数据前完成首包超时探测与无缝故障转移，最多 8 次顺时针重试
> - **能力/具名模型双轨路由**：具名模型按权重直接匹配上游渠道；能力模型通过一致性哈希环将同一 Agent Session 的调用稳定路由到同一渠道，兼顾低成本渠道优先与单渠道过载保护
> - **自研双缓冲异步计费引擎**：Java Billing Engine 基于 ConcurrentHashMap + AtomicLong CAS 实现内存级无锁计费预聚合，通过 AtomicReference 原子 Swap 双缓冲机制触发批量刷新（定时/容量/积压三触发），快照异步执行 Redis Lua 原子批量扣费与 MySQL 批量落账，预留 Disruptor RingBuffer 升级路径应对极端吞吐，通过 eventId 幂等键 + 数据库 UNIQUE 约束保证 at-least-once 下数据一致性
> - 实现 OpenAI 兼容 SSE 流式代理：逐行解析 + 实时 Flush + 上下游 context 取消联动，每连接仅一个主 goroutine 读取上游写入下游；计费事件以独立 goroutine 异步投递 Kafka，热路径完全不阻塞，profile 验证流结束后 goroutine 无泄漏
> - 基于 Redis Lua 实现 RPM/TPM 滑动窗口限流与余额预检，TPM 采用预估预扣 + 流后精确修正两阶段方案；通过 Redis Pub/Sub 实现配置热更新，零停机变更
> - **水平扩展与负载均衡**：Gateway 无状态设计（所有可变状态外挂 Redis），通过 Nginx `least_conn` + 多实例水平扩展提升 SSE 并发容量，配合 `proxy_buffering off` 保障逐 chunk 实时下发；结合 TCP 内核参数调优（somaxconn / ip_local_port_range / tcp_tw_reuse）突破单机连接瓶颈

---

## Go / 基础架构方向（强调并发、性能、高可用）

> **企业内部大模型 API 治理网关** — Go 数据面负责人
> *Go 1.24 / Redis / Kafka / SSE*
>
> 用 Go 实现高并发 SSE 流式代理层，作为企业内部所有 LLM 调用的统一入口。数据面以责任链模式组织处理管线，专注热路径转发与高可用路由，控制面与计费面由 Java 服务承担。压测：300 路并发真实 SSE 下 100% 成功率、堆内存 ~48MB（45% 为 bufio I/O 缓冲）、流结束后仅 19 个常驻 goroutine 无泄漏，CPU 热点在 I/O 转发系统调用，鉴权/限流 Redis 占比极低。
>
> - **责任链模式的处理管线**：鉴权、限流、余额预检、路由、熔断、代理、计费七个阶段按序组装，每步失败即中断；流式/非流式以函数类型注入不同策略，共享 failover 重试循环
> - **双轨路由引擎**：具名模型按权重直接匹配渠道；能力模型通过一致性哈希环（FNV-1a + 虚拟节点 + 权重缩放，微基准 < 50µs）路由，以 Agent/Session 维度亲和性保证同一 Session 调用稳定落到同一渠道
> - **首包探测与各渠道独立熔断**：在 HTTP 响应头发送前通过 select 三路竞争完成首包超时探测，实现无缝故障转移；熔断状态机按渠道独立运转，OPEN 节点自动跳过路由，最多 8 次顺时针重试
> - 基于 goroutine + channel + context 实现 SSE 流式代理的高并发处理：逐行解析、实时 Flush、上下游取消联动，计费事件以独立 goroutine 异步投递 Kafka，热路径完全不阻塞
> - 基于 Redis Lua 实现原子化 RPM/TPM 滑动窗口限流，TPM 预估预扣 + 流后精确修正两阶段方案；Redis Pub/Sub 配置热更新，集成 pprof 性能分析与内置压测框架（perftest / sse-loadtest / pprof-capture 三工具链）
> - **无状态水平扩展**：Gateway 进程不持有跨请求可变状态（限流/余额/路由全外挂 Redis），配合 Nginx `least_conn` 长连接感知负载均衡 + 多实例部署突破单机 TCP backlog 瓶颈，结合 Linux 内核参数调优提升并发容量

---

## Java / 后端业务方向（强调 Spring Boot、数据一致性）

> **企业内部 MaaS 治理平台** — Java 后端开发
> *Java 21 / Spring Boot 3 / MyBatis-Plus / Redis / Kafka / MySQL 8*
>
> 参与构建三服务微服务体系：Admin 控制面提供租户、API Key、渠道、策略等全量管理 REST API；Billing 计费引擎消费 Kafka 事件并完成异步聚合扣费与账单落库。Go Gateway 侧压测：300 路并发 SSE 下堆内存 ~48MB、goroutine 无泄漏，计费链路完全异步不参与热路径。
>
> - Admin 控制面实现 18 个 REST Controller，覆盖租户/部门/用户/API Key/渠道/模型映射/定价/限流策略/余额充值/审计日志完整 CRUD，含 JWT 鉴权与上游 Key 加密存储，通过 Redis Pub/Sub 向 Go Gateway 实时推送配置变更
> - **自研双缓冲异步计费引擎**：基于 ConcurrentHashMap + AtomicLong CAS 实现内存级无锁计费预聚合，通过 AtomicReference 原子 Swap 双缓冲机制在定时/容量/积压三种触发条件下批量刷新，快照异步执行 Redis Lua 原子扣费 + MySQL 批量落账 + Kafka 提交位移，通过 eventId 幂等键与数据库 UNIQUE 约束保证 at-least-once 数据一致性；预留 Disruptor RingBuffer 升级路径，当前以低复杂度方案验证足够吞吐
> - 支持缓存感知的差异化计费：解析上游不同厂商的 cache_hit/miss/write token 字段，按四档单价精确结算（精度 1/100,000 CNY）
> - 请求日志同周期批量写入，与 billing_ledger 同事务落库保证审计完整性；优雅停机：暂停消费 → 刷空在途聚合 → 提交位移 → 关闭连接

---

## Agent / AI 应用开发方向（强调 Agent 流量治理、LLM 工程）

> **企业内部 MaaS 网关（ArkGateway）** — Agent 基础设施开发者
> *Go / Java / Redis / Kafka / LLM SSE 协议*
>
> 为 Multi-Agent 系统搭建统一 LLM 调用网关，解决企业内部 Agent 运行时的流量治理、成本归因与失控熔断问题。Gateway 提供 OpenAI 兼容 SSE 代理，Agent 框架通过标准 Header 协议接入。
>
> - 实现 Agent 会话亲和性路由：一致性哈希环以 Agent/Session 为维度生成路由键，同一 Session 内所有 Sub-Agent 的 LLM 调用稳定路由到同一上游渠道，避免上下文碎片化
> - 设计 Agent 上下文 Header 协议（X-Ark-Agent-Session-Id / Run-Id / Name / Parent-Run-Id），支持调用树级审计归因
> - 支持 prompt cache 感知的差异化计费：解析 OpenAI/Anthropic/DeepSeek 上游的缓存命中/未命中/写入 token 字段，四档单价精确扣费
> - 实现 SSE 首包超时探测与各渠道独立熔断故障转移，保障 Agent 长周期任务的流式调用稳定性
> - 设计 Agent Governance 闭环（Phase 2 设计）：任务级预算预冻结 → 在途 token 实时估算 → 超预算动态熔断并返回标准错误 SSE chunk → 精确结算与调用树审计

---

## 极简版（适合篇幅紧张时，同行排版）

> **企业级 MaaS Gateway（ArkGateway）** — 后端开发 | *Go / Java / Redis / Kafka / MySQL*
>
> - 三平面分离架构：Go 数据面以责任链模式组织处理管线，负责 SSE 流式代理与高可用路由，支持 Nginx `least_conn` + 无状态多实例水平扩展；Java Admin 控制面管理租户/Key/渠道等 18 个资源 CRUD；Java Billing 计费面独立异步聚合扣费
> - 基于一致性哈希环实现双轨路由（具名模型权重匹配 + 能力模型 Session 亲和性），搭配各渠道独立熔断状态机与 SSE 首包超时故障转移
> - 自研双缓冲异步计费引擎：ConcurrentHashMap + AtomicLong CAS 无锁内存聚合 → AtomicReference 原子 Swap 双缓冲 → 批量 Redis Lua 扣费 + MySQL 落账，eventId 幂等 + UNIQUE 约束保证数据一致性
> - 基于 Redis Lua 实现 RPM/TPM 多维度原子限流与余额管理；支持 prompt cache 感知差异化计费

---

**使用建议**：通用版适合大多数投递场景；Go 方向侧重并发/性能/高可用细节；Java 方向侧重企业级业务与数据一致性；Agent 方向侧重 LLM 工程与 Agent 基础设施。极简版适合简历空间紧张或作为附页补充。
