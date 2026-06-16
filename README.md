# ArkGateway

企业内部 MaaS Gateway：Go 数据面 + Java 控制面 / 计费面分离架构。

详细方案见 [ark-gateway/PROJECT_FINAL_PLAN.md](ark-gateway/PROJECT_FINAL_PLAN.md)。

## 仓库结构

```text
ArkGateway/
├── gateway/              # Go Edge Gateway（数据面）
│   ├── cmd/gateway/      # 入口
│   └── internal/         # auth, ratelimit, router, proxy/sse, billing...
├── admin/                # Java Control Admin（控制面）
├── billing/              # Java Billing Engine（计费面）
├── docker/               # 基础设施初始化脚本
├── docs/                 # API 范围等文档
├── docker-compose.yml    # MySQL + Redis + Kafka
└── ark-gateway/          # 项目计划与 Agent Skill
```

## 服务边界

| 服务 | 语言 | 端口（默认） | 职责 |
|------|------|--------------|------|
| **gateway** | Go 1.22+ | `:8080` | 鉴权、限流、SSE 代理、Kafka 事件投递 |
| **admin** | Java 21 + Spring Boot 3 | `:8081` | 租户、API Key、渠道、策略管理 |
| **billing** | Java 21 + Spring Boot 3 | `:8082` | Kafka 消费、聚合扣费、账单流水 |

OpenAI 兼容接口范围见 [docs/API_SCOPE.md](docs/API_SCOPE.md)。

## 前置要求

- [Docker Desktop](https://www.docker.com/products/docker-desktop/)（或 Docker Engine + Compose v2）
- Go **1.22+**
- JDK **21**（主路径：`C:\Users\20784\.jdks\ms-21.0.10`）
- Maven **3.9+**

## 本地开发启动

### 1. 启动基础设施

三个中间件统一由项目根目录的 `docker-compose.yml` 管理，容器名为 **`my-mysql`**、**`my-redis`**、**`my-kafka`**，共享网络 `ark-infra`。

```powershell
cd G:\ArkGateway
docker compose up -d
```

若你之前用 `docker run` 单独启动了同名容器，需先停掉再交给 Compose 接管（**MySQL 数据卷会随容器删除而丢失，如有数据请先备份**）：

```powershell
docker stop my-redis my-mysql
docker rm my-redis my-mysql
docker compose up -d
```

仅补启 Kafka（MySQL / Redis 已由本 Compose 管理时）：

```powershell
docker compose up -d kafka kafka-init
```

等待 MySQL、Redis、Kafka 健康：

```powershell
docker compose ps
```

默认连接信息（亦见 [.env.example](.env.example)）：

| 组件 | 容器名 | 地址 | 账号 |
|------|--------|------|------|
| MySQL | `my-mysql` | `localhost:3306` | 库 `ark_gateway`，用户 `ark` / `ark123`，root / `root` |
| Redis | `my-redis` | `localhost:6379` | 无密码 |
| Kafka | `my-kafka` | `localhost:9092` | 主题 `ark.billing.events`（自动创建） |

### 2. 启动 Go Gateway

```powershell
cd gateway
go run ./cmd/gateway
```

验证：

```powershell
curl.exe http://localhost:8080/health
```

### 3. 启动 Java Admin

```powershell
cd G:\ArkGateway
mvn -pl admin spring-boot:run
```

验证：

```powershell
curl.exe http://localhost:8081/health
curl.exe http://localhost:8081/actuator/health
```

### 4. 启动 Java Billing

新开终端：

```powershell
cd G:\ArkGateway
mvn -pl billing spring-boot:run
```

验证：

```powershell
curl.exe http://localhost:8082/health
curl.exe http://localhost:8082/actuator/health
```

### 5. 停止基础设施

```powershell
docker compose down
```

保留数据卷：

```powershell
docker compose down
```

清空数据卷：

```powershell
docker compose down -v
```

## 构建验证

```powershell
# Go
cd gateway
go build ./...

# Java（全模块）
cd ..
mvn -q -DskipTests package
```

## Day 1 交付清单

- [x] 多模块仓库：`gateway` / `admin` / `billing` 边界清晰
- [x] Docker Compose：MySQL 8、Redis 7、Kafka 3.7
- [x] 各服务可本地启动（健康检查端点）
- [x] OpenAI 兼容范围文档：[docs/API_SCOPE.md](docs/API_SCOPE.md)

## 下一步（Day 2）

- MySQL DDL 与 Flyway / Liquibase 迁移
- 初始化测试数据

## 参考

- [PROJECT_FINAL_PLAN.md](ark-gateway/PROJECT_FINAL_PLAN.md) — 15 天 Alpha 计划
- [SKILL.md](ark-gateway/SKILL.md) — 编码规范与热路径约束
- [reference.md](ark-gateway/reference.md) — 速查表
