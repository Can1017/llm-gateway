# ArkGateway

企业内部 MaaS Gateway：在**不暴露上游原始 Key** 的前提下，为员工与内部应用提供 OpenAI 兼容 API，并完成鉴权、限流、配额、路由、熔断、故障转移、异步计费与审计。

详细架构与实现说明见 [ark-gateway/PROJECT_FINAL_PLAN.md](ark-gateway/PROJECT_FINAL_PLAN.md)。

## 架构概览

```text
Employee / Internal App
        │  Authorization: Bearer <gateway-api-key>
        ▼
┌─────────────────────────────────────────────────────────┐
│  Go Gateway (:8080)          数据面 · SSE 热路径          │
│  Auth → RateLimit → Balance → Router → CB → SSE Proxy   │
└───────────────────────────┬─────────────────────────────┘
                            │ Kafka BillingEvent（异步）
                            ▼
┌─────────────────────────────────────────────────────────┐
│  Java Billing Engine (:8082)  计费面                      │
│  内存聚合 → Redis Lua 扣费 → billing_ledger / request_log │
└───────────────────────────┬─────────────────────────────┘
                            │ 配置 / 余额 / 定价
┌───────────────────────────┴─────────────────────────────┐
│  Java Control Admin (:8081)   控制面                      │
│  租户 · Key · 渠道 · 策略 · 定价 · 可观测性查询 API        │
└───────────────────────────┬─────────────────────────────┘
                            │
                            ▼
                   Vue Admin Console (:5173)
```

**服务边界（禁止混用）：**

| 服务 | 语言 | 默认端口 | 职责 |
|------|------|----------|------|
| **gateway** | Go 1.24+ | `:8080` | 鉴权、限流、余额预检、SSE 代理、Kafka 事件投递 |
| **admin** | Java 21 + Spring Boot 3 | `:8081` | 租户/Key/渠道/策略 CRUD、余额充值、可观测性 REST API |
| **billing** | Java 21 + Spring Boot 3 | `:8082` | Kafka 消费、内存聚合、Redis 扣费、`billing_ledger` / `request_log` 批量落库 |
| **admin-console** | Vue 3 + Vite | `:5173` | 管理前端（开发调试控制台） |

OpenAI 兼容接口范围见 [docs/API_SCOPE.md](docs/API_SCOPE.md)。

## 仓库结构

```text
ArkGateway/
├── gateway/              # Go 数据面
│   ├── cmd/gateway/      # 生产入口
│   ├── cmd/perftest/     # 压测工具
│   └── internal/         # auth, ratelimit, router, proxy/sse, billing...
├── admin/                # Java 控制面
├── billing/              # Java 计费面
├── admin-console/        # Vue 管理前端
├── docker/               # MySQL init.sql + Flyway 风格迁移（V002–V010）
├── docs/                 # API 范围等文档
├── docker-compose.yml    # MySQL + Redis + Kafka
└── ark-gateway/          # 方案文档、Agent Skill、历史样例
```

## 当前实现状态（Alpha）

已完成 **Go Gateway + Java Admin + Java Billing + Vue Admin Console** 核心闭环：

- **数据面**：`POST /v1/chat/completions`（流式/非流式）、首包 Failover、熔断、一致性哈希能力模型路由、Prompt Cache 感知 usage 解析
- **控制面**：租户/部门/用户、Gateway Key、渠道与上游 Key、模型映射/定价、限流与模型访问策略组、能力模型、Lookup 下拉 API
- **计费面**：Kafka 消费 → ConcurrentHashMap 双缓冲聚合 → Redis Lua 批量扣费 → `billing_ledger`；同周期批量写入 `request_log`（**严禁 Go Gateway 直写**）
- **可观测性（Admin API + Console）**：
  - 用量统计 `GET /api/stats/tenants/{id}/usage`
  - 缓存命中率 `GET /api/stats/tenants/{id}/cache-hit-rate`
  - 请求日志 `GET /api/request-logs`
  - 计费大盘 `GET /api/billing/summary`

计费单位：`cost_units / 100_000 = 1 CNY`。

待办（生产化）：failover 事件查询 API、OLAP/Grafana、Billing 全链路压测报告等，见 PROJECT_FINAL_PLAN §10。

## 前置要求

- [Docker Desktop](https://www.docker.com/products/docker-desktop/)（或 Docker Engine + Compose v2）
- Go **1.24+**
- JDK **21** + Maven **3.9+**
- Node.js **18+**（Admin Console 前端）

可选：复制 [.env.example](.env.example) 为 `.env` 并按需修改。

## 本地开发启动

### 1. 启动基础设施

```powershell
cd G:\ArkGateway
docker compose up -d
docker compose ps   # 等待 mysql / redis / kafka 健康
```

| 组件 | 容器名 | 地址 | 默认账号 |
|------|--------|------|----------|
| MySQL 8 | `my-mysql` | `localhost:3306` | 库 `ark_gateway`，用户 `ark` / `ark123` |
| Redis 7 | `my-redis` | `localhost:6379` | 无密码 |
| Kafka 3.9 | `my-kafka` | `localhost:9092` | 主题 `ark.billing.events` |

若曾用 `docker run` 单独启动同名容器，需先 `docker stop` / `docker rm` 后再 `docker compose up -d`（注意 MySQL 数据卷）。

### 2. 启动 Go Gateway

```powershell
cd gateway
go run ./cmd/gateway
curl.exe http://localhost:8080/health
```

### 3. 启动 Java Admin

```powershell
cd G:\ArkGateway
mvn -pl admin spring-boot:run
curl.exe http://localhost:8081/actuator/health
```

### 4. 启动 Java Billing

```powershell
cd G:\ArkGateway
mvn -pl billing spring-boot:run
curl.exe http://localhost:8082/actuator/health
```

Billing 需与 Gateway 共用 Kafka / Redis / MySQL，否则计费事件无法落库。

### 5. 启动 Admin Console（可选）

```powershell
cd admin-console
npm install
npm run dev
```

浏览器访问 http://localhost:5173 。Vite 将 `/api` 代理到 Admin `:8081`。

默认登录账号见 [admin-console/README.md](admin-console/README.md)（`admin` / `password123`）。

### 6. 停止基础设施

```powershell
docker compose down      # 保留数据卷
docker compose down -v     # 清空数据卷
```

## 调用示例

创建 Gateway Key 后（Admin Console 或 Admin REST API），对 Gateway 发起对话：

```powershell
curl.exe http://localhost:8080/v1/chat/completions `
  -H "Authorization: Bearer sk-your-gateway-key" `
  -H "Content-Type: application/json" `
  -d "{\"model\":\"text-budget\",\"messages\":[{\"role\":\"user\",\"content\":\"hello\"}],\"stream\":true}"
```

流式结束后 Gateway 异步投递 BillingEvent；Billing Engine 刷新后可在 Admin Console「计费大盘」查看费用与用量。

## 构建验证

```powershell
# Go
cd gateway
go test ./...
go build ./...

# Java（全模块）
cd ..
mvn -q -DskipTests package

# Admin Console
cd admin-console
npm run build
```

## 文档索引

| 文档 | 说明 |
|------|------|
| [PROJECT_FINAL_PLAN.md](ark-gateway/PROJECT_FINAL_PLAN.md) | 架构设计、实现状态、Phase 3 可观测性 |
| [docs/API_SCOPE.md](docs/API_SCOPE.md) | OpenAI 兼容接口范围 |
| [SKILL.md](ark-gateway/SKILL.md) | 编码规范与热路径约束 |
| [reference.md](ark-gateway/reference.md) | 速查表 |
| [admin-console/README.md](admin-console/README.md) | 前端模块与路由 |

## 许可证

内部企业项目；对外分发策略以组织规定为准。
