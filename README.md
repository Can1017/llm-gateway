# LLM Gateway

面向企业内部应用与 AI Agent 调用的多渠道大模型 API 网关。在**不暴露上游原始 API Key** 的前提下，提供 OpenAI 兼容的流式/非流式统一入口，完成鉴权、余额预检、分布式限流、双轨路由、熔断故障切换、异步计费与审计。

架构设计与可靠性细节见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)，接口规范见 [docs/API_SCOPE.md](docs/API_SCOPE.md)。

## 架构概览

系统采用**数据面、控制面、计费面三平面分离**架构，Go 负责低延迟高并发长连接转发，Java 负责管理后台配置与异步账务落库，中间件通过 Redis 与 Kafka 解耦：

```text
Client / AI Agent
        │  Authorization: Bearer <gateway-api-key>
        ▼
┌─────────────────────────────────────────────────────────┐
│  Nginx (least_conn, proxy_buffering off)                │
└───────────────────────────┬─────────────────────────────┘
                            ▼
┌─────────────────────────────────────────────────────────┐
│  Go Gateway (:8080)          数据面 · SSE 热路径          │
│  Auth → Balance → RateLimit → Router → CB → SSE Proxy   │
│  有界异步投递器（4 workers / 1024 queue） · 本地审计直写   │
└─────────────┬─────────────────────────────┬─────────────┘
              │ Kafka (结算事件)             │ 本地待核对审计 / 停机回放日志
              ▼
┌─────────────────────────────────────────────────────────┐
│  Java Billing Engine (:8082)  计费面                      │
│  双缓冲聚合 → MySQL 三态锁账 → Redis Lua 扣费 → 提交位移   │
└───────────────────────────┬─────────────────────────────┘
                            │ Redis 快照，路由与价格变更经 Pub/Sub 通知
┌───────────────────────────┴─────────────────────────────┐
│  Java Control Admin (:8081)   控制面                      │
│  租户 · Key · 渠道 · 策略 · 四档定价 · 可观测性查询 API     │
└───────────────────────────┬─────────────────────────────┘
                            │
                            ▼
                   Vue Admin Console (:5173)
```

| 服务 | 技术栈 | 默认端口 | 职责 |
|------|--------|----------|------|
| **gateway** | Go 1.24+ | `:8080` | 鉴权、余额预检、RPM/TPM 限流、双轨路由、熔断、SSE/同步代理、Kafka 投递 |
| **admin** | Java 21 + Spring Boot 3 | `:8081` | 租户/Key/渠道/模型/策略 CRUD、余额充值、Redis Pub/Sub 热更新、可观测性 API |
| **billing** | Java 21 + Spring Boot 3 | `:8082` | Kafka 消费、内存聚合、MySQL 状态机落账、Redis Lua 扣费、`request_log` 批量写入 |
| **admin-console** | Vue 3 + Vite | `:5173` | 控制面配置与计费/用量调试前端 |

## 核心特性

### 1. 流式代理、容错与高并发连接池
- **首完整事件提交与故障切换**：流式请求（SSE）在读到首个可转发的完整数据事件时才提交 `HTTP 200` 响应头，避免慢响应头或心跳掩盖上游卡死；提交前遇到可重试错误时尝试切备并保留嵌套 `tools` Schema 键序与数字精度，提交后禁止切备重发。
- **精细化故障归因**：禁用上游重定向、透传上游请求 ID 与不可重试的 4xx 错误而不误触发熔断；提交后上游断流计入熔断，客户端断开与下游写/刷新失败零误杀。
- **连接池复用与超时分离**：全局共享 `http.Transport`（显式配置空闲连接上限与回收超时），将建连超时限制在 `DialContext` 拨号阶段，避免误杀慢同步请求；SSE 收到 `data: [DONE]` 后执行 `15 ms / 512 B` 有界尾部排空以兼顾连接复用与防挂死；同步响应超过 `8 MiB` 立即拒收并返回 `502`。

### 2. 双轨路由与配置热更新
- **具名模型路由**：在候选池内按映射权重随机抽选。两个可用渠道权重为 1 和 3 时，首次选中的概率分别为 25% 和 75%。遇配置失效时排除该映射，再从剩余候选中抽选。
- **能力模型路由**：按候选渠道及权重复用一致性哈希环，使用 FNV-1a 和64 位混合函数分散虚拟节点，支持按 Agent/Session 维度实现会话亲和路由，减少多轮对话在多渠道间的漂移；故障切换时沿环顺时针查找下一个健康节点。
- **配置热更新**：Go 通过 Redis Pub/Sub 失效渠道与模型映射缓存，重订阅时全清。Java Billing 订阅同一主题的价格变更，调度时提前重试待计价批次，单价从 Redis 读取并在批内复用。已归档事件保留原金额。

### 3. 分布式两阶段限流与 Agent 工具预扣
- **Redis Lua 滑动窗口**：多实例共享 60 秒 RPM/TPM 滑动窗口，进门预扣、流后按真实 `usage` 修正；余额不足在预扣前返回 402，选路失败释放 RPM 和 TPM，明确遭上游拒绝且没有不确定尝试时只退 TPM；支持 `NOSCRIPT` 自动重载。
- **严格用量校验**：区分显式零用量、缺失用量与非法/矛盾用量（含负值、残缺字段及异常缓存分桶），防止缺失或矛盾回执被静默清零；可选流式主动注入 `include_usage` 并在上游返回 `400` 时同渠道回退。
- **Agent 顶层 `tools` 估算**：内置轻量单遍 JSON 扫描器，将顶层 `tools` 定义纳入 TPM 预扣（格式与键序不变，安全处理未配对 UTF-16 代理字符），降低短正文携带大工具集时的并发超放风险，复杂枚举仍可能低估。

### 4. 异步计费与跨存储一致性
- **有界背压与审计隔离**：Go 侧使用 `4 worker / 1024` 有界队列投递结算事件；待核对异常单绕开 Kafka 队列直写本地审计日志；停机收到 `SIGTERM` 时排空超时后取消重试并将已入队未送达事件写入完整回放日志。
- **批次位移统一封存**：Java 消费端在锁内将当前批事件与各分区最大 `offset+1` 封装为不可变快照，整批确认完成后才提交 Kafka 位移，避免提交尚未处理的下一批位移。
- **MySQL 优先三态扣款**：先落 MySQL `billing_event`（锁定扣款对象与金额快照，复合唯一索引 `(tenant_id, request_id)` 防跨租户撞单）→ 推进至 `DEDUCTING` → 携带精确凭据调用 Redis Lua 扣减余额（7 天幂等记录）→ 回写 `CONSUMED`；极端崩溃且凭据缺失/冲突时转入 `RECONCILE_REQUIRED` 人工核对。
- **四档 Prompt Cache 计费**：支持缓存命中、缓存写入、未命中输入与输出四档单价计算，并在 Go 与 Java 双端复核明细合法性。

## 仓库结构

```text
llm-gateway/
├── gateway/                  # Go 数据面
│   ├── cmd/gateway/          # 服务入口
│   ├── cmd/billing-replay/   # 校验并重投失败的结算事件
│   ├── cmd/perftest/         # 性能测试工具
│   ├── cmd/pprof-capture/    # pprof 采样工具
│   ├── cmd/sse-loadtest/     # SSE 并发压测工具
│   └── internal/             # auth, balance, billing, circuitbreaker, config,
│                             # loadtest, openai, proxy/sse, ratelimit, router...
├── admin/                    # Java 控制面（Spring Boot 3）
├── billing/                  # Java 计费面（Spring Boot 3）
├── admin-console/            # Vue 3 + Vite 管理前端
├── docker/mysql/
│   ├── init.sql              # 初始化建表与种子数据
│   └── migrations/           # 增量迁移脚本（V002–V011）
├── docs/
│   ├── ARCHITECTURE.md       # 架构与可靠性设计说明
│   ├── API_SCOPE.md          # 接口范围与错误规范
│   └── openapi.yaml          # Admin OpenAPI 定义
└── docker-compose.yml        # 全栈编排：MySQL, Redis, Kafka, Nginx, Gateway×3, Admin, Billing
```

## 快速启动

### 方式一：Docker Compose 全栈部署

```bash
docker compose build
docker compose up -d
```

启动后默认端口：

| 入口 | 地址 | 说明 |
|------|------|------|
| **Nginx → Gateway** | `http://localhost:8080` | OpenAI 兼容 API（`/v1/chat/completions`） |
| Admin 控制面 | `http://localhost:8081` | REST API 与 `/actuator/health` |
| Billing 计费面 | `http://localhost:8082` | 仅健康检查 `/actuator/health` |
| Admin Console | `http://localhost:5173` | 需在 `admin-console/` 单独运行 `npm run dev` |

健康检查：

```bash
curl http://localhost:8080/health
curl http://localhost:8081/actuator/health
curl http://localhost:8082/actuator/health
```

> 水平扩展：当前 compose 编排为固定实例 `gateway-1` / `gateway-2` / `gateway-3`。如需新增实例，请在 `docker-compose.yml` 追加 `gateway-N` 并在 `gateway/deploy/nginx-container.conf` 的 upstream 中登记（不要使用 `--scale gateway-1=...`）。

### 方式二：本地进程直跑（适合开发调试）

前置依赖：Go 1.24+、JDK 21、Maven 3.9+、Node.js 18+、Docker。

```bash
# 1. 启动基础设施
docker compose up -d mysql redis kafka kafka-init
docker compose ps

# 2. 启动 Go Gateway（新终端）
cd gateway && go run ./cmd/gateway

# 3. 启动 Java Admin（仓库根目录，新终端）
mvn -pl admin spring-boot:run

# 4. 启动 Java Billing（仓库根目录，新终端）
mvn -pl billing spring-boot:run

# 5. 启动管理前端（可选，新终端）
cd admin-console && npm install && npm run dev
```

默认基础设施连接信息（见 `docker-compose.yml`）：

| 组件 | 地址 | 默认库/账号/主题 |
|------|------|------------------|
| MySQL 8 | `localhost:3306` | 库 `ark_gateway`，用户 `ark` / `ark123` |
| Redis 7 | `localhost:6379` | 无密码 |
| Kafka (KRaft) | `localhost:9092` | 主题 `ark.billing.events` |

停止基础设施：

```bash
docker compose down      # 保留数据卷
docker compose down -v   # 清空数据卷
```

## 调用示例

在 Admin Console 或通过 Admin API 创建租户与 Gateway API Key 后发起流式对话：

```bash
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer sk-your-gateway-key" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "text-budget",
    "stream": true,
    "messages": [{"role": "user", "content": "Hello"}]
  }'
```

支持通过请求头 `X-Request-Id` 传入租户内幂等请求号，响应头返回 `X-Trace-Id` 用于链路排查。请求号用于账务去重，重复 HTTP 请求仍可能产生多次推理。计费单位：`cost_units / 100_000 = 1 CNY`。

## 核对用量与回放

上下文插件评测可以按 `X-Trace-Id` 关联客户端记录和网关事件，分别核对请求、上游尝试、Token 明细与 TPM 修正。关闭 Kafka 时，可从网关 JSON 日志中读取事件。这个模式不验证 MySQL 入账或供应商实际扣费。

Kafka 发送失败或队列满时，网关将完整事件写入结构化日志。请使用受信任、已停止写入的原始网关日志，保持事件 ID 不变。默认只校验并统计符合条件的记录。确认 Kafka 目标环境和主题后，用 `-send` 显式投递。

```bash
cd gateway
go run ./cmd/billing-replay -file /path/to/gateway.log
KAFKA_BOOTSTRAP_SERVERS=localhost:9092 KAFKA_BILLING_TOPIC=ark.billing.events \
  go run ./cmd/billing-replay -file /path/to/gateway.log -send
```

工具跳过成功事件、待核对审计和关闭 Kafka 时的本地评测日志。先校验全文件，再发送。中途失败可重跑，消费端按原事件 ID 和租户内请求号防重。发送计数只代表 Kafka 接收结果，最终请检查 `billing_event.status` 与余额。未归档事件按首次入账时的价格结算。

## 容器内网压测

在 Docker 环境下建议让压测容器直接加入内网访问 `http://nginx` 或 `http://gateway-1:9081`，以减少宿主机端口转发引入的干扰：

```bash
export GATEWAY_API_KEY="sk-your-gateway-key"
chmod +x gateway/deploy/run-loadtest-docker.sh
./gateway/deploy/run-loadtest-docker.sh --concurrency 300
```

也可以手动运行：

```bash
docker compose --profile loadtest run --rm sse-loadtest \
  -gateway http://nginx \
  -api-key "$GATEWAY_API_KEY" \
  -concurrency 300 \
  -body-file /etc/arkgateway/example_request.json
```

## 构建与测试

```bash
# Go 数据面
cd gateway
go vet ./...
go test ./...
go build ./...
go test -race ./internal/{router,config,proxy/sse,openai,ratelimit,billing}
cd ..
# 有 redis-server 和 redis-cli 时，启动隔离实例验证乱序准入、字段过期与精确扣款
bash scripts/test-redis.sh

# Java 控制面与计费面（仓库根目录）
mvn test
mvn -DskipTests package

# Admin Console
cd admin-console
npm run build
```

## 文档导航

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — 架构设计、状态机、一致性保障与已知工程限制
- [docs/API_SCOPE.md](docs/API_SCOPE.md) — 对外/对内接口规范、请求头约定与错误码
- [docs/openapi.yaml](docs/openapi.yaml) — Admin REST OpenAPI 规范
- [admin-console/README.md](admin-console/README.md) — 管理控制台使用说明

## 致谢与来源说明

本项目的初始架构与基础骨架参考并基于上游开源仓库 [Always-Swiftie/ArkGateway](https://github.com/Always-Swiftie/ArkGateway)（固定基线提交 `b49eed4`），在此基础上重点完成了 SSE 首事件提交与故障归因解耦、连接池复用与超时分离、Redis Lua 三态用量与 Agent 工具 TPM 预扣、异步计费三态状态机与分区位移封存、有界背压队列及停机回放等可靠性增强与测试验证。

> **授权说明**：截至当前核查，上游仓库未提供 `LICENSE` 文件，因此本仓库**未额外添加开源许可证**。如需用于商业用途或二次分发，请自行核实上游授权情况。
