# LLM Gateway Admin Console

管理与调试控制台：调用 Java Admin REST API，用于维护租户、API Key、模型渠道、策略配置，并查看计费汇总、用量统计、缓存命中率与请求审计日志。

Gateway 推理与 SSE 压测不在本控制台范围内，请直接访问 `:8080` 或使用 `gateway/cmd/sse-loadtest`。

## 前置条件

1. 基础设施已启动：`docker compose up -d mysql redis kafka kafka-init`
2. **Admin** 服务运行在 `:8081`
3. 查看计费、用量与请求日志时，需同时运行 **Billing**（`:8082`）与 **Gateway**（`:8080`）

```bash
# 在仓库根目录启动 Admin 后端
mvn -pl admin spring-boot:run
```

## 启动前端

```bash
cd admin-console
npm install
npm run dev
```

浏览器访问 `http://localhost:5173`。Vite 开发服务器会将 `/api` 代理至 `http://localhost:8081`，无需额外配置 CORS。

## 默认账号

| 用户名 | 密码 | 角色 |
|--------|------|------|
| `admin` | `password123` | `SUPER_ADMIN` |

种子数据定义于 `docker/mysql/init.sql`（部署至非开发环境前请立即修改默认口令）。

## 功能模块

### 控制面配置

| 模块 | 路径 | 角色 |
|------|------|------|
| 首页 / 近 7 日概览 | `/home` | `SUPER` / `TENANT` |
| 租户管理 | `/tenants` | `SUPER_ADMIN` |
| 内部用户 | `/users` | `SUPER` / `TENANT` |
| 部门管理 | `/departments` | `SUPER` / `TENANT` |
| 限流策略 | `/rate-limit-policies` | `SUPER` / `TENANT` |
| 模型访问策略 | `/model-access-policies` | `SUPER` / `TENANT` |
| 渠道与上游 Key | `/channels` | `SUPER_ADMIN` |
| 模型映射 | `/model-mappings` | `SUPER_ADMIN` |
| 能力模型 | `/capability-models` | `SUPER_ADMIN` |
| 模型定价 | `/model-prices` | `SUPER_ADMIN` |
| Admin 用户 | `/admin-users` | `SUPER_ADMIN` |
| API Key 详情 | `/keys/:id` | `SUPER` / `TENANT` |

### 可观测性与账务查询

| 模块 | 路径 | 数据来源 |
|------|------|----------|
| 计费大盘 | `/billing-summary` | `billing_ledger` |
| 用量统计 | `/usage-stats` | `billing_ledger` |
| 缓存命中率 | `/cache-hit-rate` | `billing_ledger`（缓存 Token 列） |
| 请求日志 | `/request-logs` | `request_log`（Billing 批量写入） |

各页面底部提供调试面板用于查看最近一次 API 响应 JSON，表单选择器通过 `/api/lookups/*` 加载下拉项。

## 生产构建

```bash
npm run build
npm run preview
```

## 使用说明

- Gateway API Key 明文仅在创建时返回一次，关闭弹窗后无法再次查看。
- 计费显示口径：`cost_units / 100_000 = 1 CNY`。
- 若计费大盘或用量数据为空，请确认 Billing 服务已正常消费 Kafka 并写入 `billing_ledger`。
