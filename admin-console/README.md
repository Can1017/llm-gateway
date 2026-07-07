# ArkGateway Admin Console

内部开发调试控制台：调用 Java Admin REST API、观察 JSON 响应、验证控制面配置与可观测性数据。

Gateway SSE 推理测试不在本控制台范围内，请直接对 `:8080` 发 curl 或使用 `gateway/cmd/perftest`。

## 前置条件

1. 基础设施：`docker compose up -d`（MySQL / Redis / Kafka）
2. **Admin** 后端：`:8081`
3. 查看计费/用量/请求日志时，还需 **Billing Engine** `:8082` 与 **Gateway** `:8080` 产生数据

```powershell
cd G:\ArkGateway
mvn -pl admin spring-boot:run
```

## 启动前端

```powershell
cd G:\ArkGateway\admin-console
npm install
npm run dev
```

浏览器访问 http://localhost:5173

Vite 将 `/api` 代理到 `http://localhost:8081`，无需额外 CORS 配置。

## 默认账号

| 用户名 | 密码 | 角色 |
|--------|------|------|
| admin | password123 | SUPER_ADMIN |

（见 `docker/mysql/init.sql` 种子数据）

## 功能模块

### 控制面 CRUD

| 模块 | 路径 | 角色 |
|------|------|------|
| 首页 / 近 7 日概览 | /home | SUPER / TENANT |
| 租户 | /tenants | SUPER_ADMIN |
| 内部用户 | /users | SUPER / TENANT |
| 部门 | /departments | SUPER / TENANT |
| 限流策略 | /rate-limit-policies | SUPER / TENANT |
| 模型访问策略 | /model-access-policies | SUPER / TENANT |
| 渠道 & 上游 Key | /channels | SUPER_ADMIN |
| 模型映射 | /model-mappings | SUPER_ADMIN |
| 能力模型 | /capability-models | SUPER_ADMIN |
| 模型定价 | /model-prices | SUPER_ADMIN |
| Admin 用户 | /admin-users | SUPER_ADMIN |
| API Key 详情 | /keys/:id | SUPER / TENANT |

### 可观测性（Phase 3）

| 模块 | 路径 | 数据来源 |
|------|------|----------|
| 计费大盘 | /billing-summary | `billing_ledger` |
| 用量统计 | /usage-stats | `billing_ledger` |
| 缓存命中率 | /cache-hit-rate | `billing_ledger`（cache token 列） |
| 请求日志 | /request-logs | `request_log`（Billing Engine 从 Kafka 批量写入） |

各页面底部有 **调试面板**，展示最近一次 API 响应 JSON。

Lookup 下拉组件（`TenantSelect`、`ApiKeySelect` 等）避免手填 ID，数据来自 `/api/lookups/*`。

## 构建

```powershell
npm run build
npm run preview
```

## 说明

- Gateway Key 明文仅在创建时展示一次，关闭后不可再查。
- 费用显示：`cost_units / 100_000 = 1 CNY`。
- 若计费大盘/用量为空，请确认 Billing Engine 已消费 Kafka 并写入 `billing_ledger`。
