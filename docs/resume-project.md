# 简历项目简介 - ArkGateway

> 适用于后端、基础架构、Java 业务后端、AI Agent 平台等方向。建议正式简历优先使用「通用版」或「极简版」，面试前再按岗位侧重点展开技术细节。

---

## 通用版（推荐）

**ArkGateway 企业级 MaaS 网关** | 核心开发者  
*Go 1.24 / Java 21 / Spring Boot 3 / Redis / Kafka / MySQL / Docker / Nginx*

面向企业内部 LLM 调用场景，设计并实现统一 MaaS Gateway，屏蔽上游模型供应商 Key，向员工与业务系统提供 OpenAI 兼容接口。系统采用数据面、控制面、计费面三平面分离架构：Go Gateway 负责鉴权、限流、路由、熔断、SSE 流式代理与 Kafka 事件投递；Java Admin 负责租户、API Key、渠道、模型与策略配置；Java Billing 负责异步聚合扣费、账单落库与请求审计。

- 设计 Go 数据面请求管线，按鉴权、RPM/TPM 限流、余额预检、路由、熔断、代理、计费事件投递分阶段处理，失败即快速返回标准错误；SSE 热路径保持无阻塞，计费与审计通过 Kafka 异步解耦。
- 实现 OpenAI 兼容的流式/非流式代理能力，基于逐行 SSE 解析、实时 `Flush`、上下游 `context` 取消联动处理长连接转发；压测与 pprof 验证 300 路真实 SSE 并发下成功率 100%，流结束后 goroutine 无泄漏。
- 实现具名模型与能力模型双轨路由：具名模型按权重匹配上游渠道，能力模型基于 FNV-1a 一致性哈希环与虚拟节点实现 Agent/Session 级亲和路由，降低会话在多渠道间漂移的概率。
 完成全栈 Docker Compose 容器化部署，一键编排 MySQL / Redis / Kafka (KRaft) / Nginx / Admin / Billing 与 3 个 Gateway 实例；Nginx `least_conn` 按活跃连接数分发 SSE 长连接，避免传统轮询在长连接场景下的负载倾斜；提供容器内网压测工具绕过 Docker 端口转发瓶颈，结合 pprof 验证单实例 SSE 并发上限与 goroutine 零泄漏。


## Go / 基础架构方向

**企业内部 LLM API 高并发网关** | Go 数据面开发  
*Go / Redis / Kafka / Nginx / SSE / pprof*

负责实现高并发 Go Gateway 数据面，为企业内部 LLM 调用提供统一 OpenAI 兼容入口，重点解决 SSE 长连接转发、上游故障转移、限流扣费前置校验与无状态水平扩展问题。

- 设计请求处理流水线，将鉴权、限流、余额预检、路由、熔断、SSE 代理、计费事件投递拆分为清晰阶段；流式与非流式请求共用路由与 Failover 框架，降低重复实现。
- 实现 SSE 逐行读取与实时转发，使用 `http.Flusher` 保证 chunk 级下发；通过下游断开触发上游 context 取消，避免长连接泄漏与无效上游消耗。
- 基于一致性哈希环实现能力模型路由，支持权重缩放虚拟节点与 Agent/Session 亲和性；故障转移时从当前环位置顺时针寻找下一个健康渠道，而非随机重试。
- 实现渠道级熔断状态机 `CLOSED -> OPEN -> HALF_OPEN -> CLOSED`，结合首包超时、上游 HTTP 错误、连续失败阈值跳过异常渠道；当前熔断状态为实例内存维护，已预留 Redis 同步扩展空间。
- 使用 Redis Lua 实现分布式 RPM/TPM 限流与 TPM reconcile，保证 Gateway 多实例部署下限流操作原子一致；压测验证 Redis 鉴权/限流不构成 SSE 热路径主要瓶颈。
- 建设 `sse-loadtest`、`pprof-capture` 与容器内网压测工具链，定位 CPU 热点主要集中在 SSE 写回与系统调用，为 Nginx `least_conn` + 多 Gateway 实例扩展提供依据。

---

## Java / 后端业务方向

**企业 MaaS 控制面与异步计费系统** | Java 后端开发  
*Java 21 / Spring Boot 3 / MyBatis-Plus / Kafka / Redis / MySQL*

参与构建 MaaS Gateway 控制面与计费面，支撑租户/API Key/渠道/模型/限流策略管理、上游 Key 安全存储、异步扣费、账单审计与可观测性查询。

- 实现 Admin 控制面 REST API，覆盖租户、部门、用户、Gateway API Key、渠道、模型映射、定价、限流策略、余额充值、请求日志与用量统计等模块；通过 JWT 鉴权与上游 Key 加密存储保护敏感数据。
- 设计配置热更新机制，Admin 修改渠道、模型映射、策略后通过 Redis Pub/Sub 通知 Go Gateway 刷新本地缓存，避免服务重启带来的调用中断。
- 实现 Billing Engine 异步计费链路：消费 Gateway Kafka BillingEvent，按租户/用户、模型、渠道、价格维度在内存聚合，定时或达到容量阈值后批量扣费并写入账本。
- 基于 `ConcurrentHashMap`、`AtomicLong` 与 `AtomicReference` 实现双缓冲聚合，消费线程持续写入新缓冲，Flush 线程独占旧快照执行 Redis Lua 扣费和 MySQL 批量落库，减少锁竞争与数据库写放大。
- 通过 eventId 去重、ledgerNo Redis 幂等键、数据库唯一约束与 Kafka 手动位移提交，保证重复消费和进程重启场景下不重复扣费、不丢审计记录。
- 支持 prompt cache 感知计费，解析上游 usage 中 cache hit/miss/write 与 completion token，按四档价格计算成本并落库，支撑缓存命中率与成本分析。

---

## AI Agent / LLM 工程方向

**企业内部 Agent 流量治理网关** | LLM 基础设施开发  
*Go / Java / Redis / Kafka / OpenAI API / SSE*

面向企业 Multi-Agent 和内部应用调用 LLM 的治理需求，构建统一网关管理模型访问、会话亲和路由、上游故障转移、预算限流、成本归因与请求审计。

- 提供 OpenAI 兼容 `POST /v1/chat/completions` 接口，支持流式 SSE 代理，使内部 Agent 框架无需感知上游模型供应商差异。
- 基于 Agent/Session 维度提取哈希键，在能力模型路由中保证同一会话尽量稳定落到同一上游渠道，降低多轮调用中上下文/缓存命中漂移。
- 通过 Gateway API Key 维度实现员工/应用级治理，统一完成鉴权、RPM/TPM 限流、余额预检、模型访问策略和请求审计，避免上游原始 Key 泄露。
- 实现上游首包超时探测与渠道级熔断，保障长周期 Agent 任务在上游故障时可在响应开始前无缝切换渠道。
- 实现 prompt cache 感知计费与请求日志落库，支持按租户、用户、模型、渠道分析调用成本、缓存命中率、TTFB 与失败原因。

---

## 极简版（简历空间紧张时）

**ArkGateway 企业级 MaaS 网关** | 后端开发  
*Go / Java / Spring Boot / Redis / Kafka / MySQL / Docker*

- 设计并实现企业内部 LLM API 统一网关，采用 Go 数据面、Java 控制面、Java 计费面三平面分离架构，提供 OpenAI 兼容 SSE/非流式代理、鉴权、限流、路由、熔断、计费与审计能力。
- 基于一致性哈希环实现能力模型 Session 亲和路由，结合渠道级熔断与首包 Failover，在上游非 200 或首包超时时沿环切换下一个可用渠道。
- 使用 Redis Lua 实现多实例一致的 RPM/TPM 原子限流，TPM 采用预估预扣与流后修正；Gateway 无状态部署，支持 Nginx `least_conn` 多实例水平扩展。
- 设计 Kafka 异步计费链路，Billing Engine 通过双缓冲内存聚合、Redis Lua 批量扣费、MySQL 批量落账与幂等控制保障 at-least-once 场景下的数据一致性。
- 完成 Docker Compose 全栈部署与容器内网压测工具，结合 pprof 定位 SSE 转发热点并验证高并发长连接下 goroutine 无泄漏。

---

## 面试展开提示

- **问架构**：强调三平面分离、Gateway 热路径轻量化、计费异步化、配置热更新。
- **问 Go 并发**：讲 SSE 逐行转发、`Flush`、context 取消、pprof 结果、无状态多实例扩展。
- **问路由/高可用**：讲具名模型权重路由、能力模型一致性哈希、首包 Failover、渠道级熔断。
- **问数据一致性**：讲 Kafka at-least-once、eventId/traceId 幂等、Redis Lua 扣费、MySQL 唯一约束、位移提交时机。
- **问性能压测**：讲宿主机端口转发与容器内网压测差异、Nginx `least_conn`、SSE 长连接下单实例容量和水平扩展策略。
