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
├── docker-compose.yml    # 全栈：MySQL + Redis + Kafka + Gateway×3 + Nginx + Admin + Billing
└── ark-gateway/          # 方案文档、Agent Skill、历史样例
```

## 快速启动（Docker 全栈部署）

一条命令启动全部 7 个服务：3 × Go Gateway → Nginx 负载均衡 → Java Admin + Billing → MySQL / Redis / Kafka。

```powershell
docker compose build
docker compose up -d
```

启动后端口：

| 入口 | 端口 | 说明 |
|------|------|------|
| **Nginx → Gateway** | `:8080` | OpenAI 兼容 API（`/v1/chat/completions`） |
| Admin 控制面 | `:8081` | REST API + Actuator `/actuator/health` |
| Billing 计费面 | `:8082` | 无对外 REST，仅健康检查 |
| Admin Console | `:5173` | Vue 管理前端（需单独 `npm run dev`） |

验证：

```powershell
# Gateway 健康检查（通过 Nginx）
curl.exe http://localhost:8080/health

# Admin 健康检查
curl.exe http://localhost:8081/actuator/health

# Billing 健康检查
curl.exe http://localhost:8082/actuator/health
```

**水平扩展**：当前 compose 固定 3 个 Gateway 服务（`gateway-1/2/3`）。增加实例需：
1. 在 `docker-compose.yml` 复制 `gateway-N` 服务块
2. 在 `gateway/deploy/nginx-container.conf` 的 upstream 追加 `server gateway-N:9081 ...`

> 不要用 `--scale gateway-1=...`：服务名是固定的 `gateway-1/2/3`，不是单一可 scale 的服务。

### 容器内网 SSE 压测（推荐，避免 Windows `connect refused`）

在 Windows 上从宿主机打 `http://127.0.0.1:8080`，500 并发常因 **Docker Desktop 端口转发** 出现 `actively refused`（status 0），不代表 Gateway 真实容量。

**做法：** 让压测程序加入 `ark-infra` 网络，直接访问 `http://nginx`（或单实例 `http://gateway-1:9081`）。

```powershell
# 1. 全栈已启动
docker compose up -d

# 2. 设置 API Key（Admin 中创建的 Gateway Key）
$env:GATEWAY_API_KEY = "sk-你的Key"

# 3. 容器内压测（结果写入 gateway/loadtest-results/）
.\gateway\deploy\run-loadtest-docker.ps1 -Concurrency 500

# 只测单个 Gateway 实例（绕过 Nginx）
.\gateway\deploy\run-loadtest-docker.ps1 -Target gateway-1 -Concurrency 200
```

**WSL / Linux：**

```bash
export GATEWAY_API_KEY=sk-你的Key
chmod +x gateway/deploy/run-loadtest-docker.sh
./gateway/deploy/run-loadtest-docker.sh --concurrency 500
```

**手动 compose：**

```powershell
docker compose --profile loadtest run --rm sse-loadtest `
  -gateway http://nginx `
  -api-key $env:GATEWAY_API_KEY `
  -concurrency 500 `
  -body-file /etc/arkgateway/example_request.json
```

| 压测目标 URL | 验证范围 |
|--------------|----------|
| `http://nginx` | Nginx + 3 Gateway + 上游全链路 |
| `http://gateway-1:9081` | 单实例 Gateway 上限 |
| `http://127.0.0.1:8080`（宿主机） | 含 Windows 端口映射，**不适合极限并发** |

---

## 当前实现状态（Alpha）

已完成 **Go Gateway + Java Admin + Java Billing + Vue Admin Console** 核心闭环：

- **数据面**：`POST /v1/chat/completions`（流式/非流式）、首包 Failover、各渠道独立熔断、一致性哈希能力模型路由、Prompt Cache 感知 usage 解析
- **控制面**：租户/部门/用户、Gateway Key、渠道与上游 Key、模型映射/定价、限流与模型访问策略组、能力模型、Lookup 下拉 API
- **计费面**：Kafka 消费 → ConcurrentHashMap 双缓冲聚合 → Redis Lua 批量扣费 → `billing_ledger`；同周期 `request_log` 批量写入
- **高可用与扩展**：Nginx `least_conn` + 多实例水平扩展，压测验证 300 路并发 SSE 下 100% 成功率、堆内存 ~48MB、goroutine 无泄漏
- **可观测性**：用量统计、缓存命中率、请求日志、计费大盘 REST API + Admin Console 可视化

计费单位：`cost_units / 100_000 = 1 CNY`。  待办见 [PROJECT_FINAL_PLAN](ark-gateway/PROJECT_FINAL_PLAN.md) §10。

---

## 本地开发启动（进程直跑，适合频繁迭代）

如果你需要频繁修改代码并快速验证，可以用进程直跑代替 Docker 构建。前置要求：Go 1.24+、JDK 21、Maven 3.9+、Node.js 18+。

### 1. 启动基础设施

基础设施仍然用 Docker Compose（仅 MySQL / Redis / Kafka）：

```powershell
cd G:\ArkGateway
docker compose up -d mysql redis kafka kafka-init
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

## 压测命令
$env:GATEWAY_API_KEY="sk-xxx"
go run ./cmd/pprof-capture `
  -pprof http://127.0.0.1:6060 `
  -gateway http://127.0.0.1:8080 `
  -concurrency 100 `
  -cpu-seconds 30 `
  -body-file ./cmd/sse-loadtest/example_request.json `
  -out ./profiles

## 推荐工作流（改代码 / Lua 后）

```
# 1. 构建并启动相关服务
docker compose up -d --build gateway-1 gateway-2 gateway-3 billing admin

# 2. 看是否起来
docker compose ps

# 3. 看日志（可选）
docker compose logs -f gateway-1 billing
只改了 Gateway
docker compose up -d --build gateway-1 gateway-2 gateway-3
```

