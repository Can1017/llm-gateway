# 接口范围与错误规范

## 设计原则

- 数据面对调用方保持 **OpenAI Chat Completions HTTP/SSE 兼容**，降低业务与应用/Agent 接入成本。
- 网关仅解析鉴权、路由、限流与计费所需的字段，消息正文与工具定义在转发时保持键序与数字精度透传。
- 服务职责严格分离：推理转发归 Go Gateway，配置与查询归 Java Admin，异步扣费与账本归 Java Billing。

## 1. Gateway 数据面接口（默认 `:8080`）

| 方法 | 路径 | 说明 |
|------|------|------|
| `POST` | `/v1/chat/completions` | 对话补全接口，支持同步 JSON 与 SSE 流式响应 |
| `GET` | `/health` | 存活与健康检查 |
| `GET` | `/ready` | 进程就绪响应，当前未探测 Redis 和 Kafka |

其余 OpenAI 端点（如 `/v1/embeddings`、`/v1/images/*`、`/v1/audio/*`）当前未在本网关实现。

### `POST /v1/chat/completions`

**请求头**

| 请求头 | 必填 | 说明 |
|--------|------|------|
| `Authorization` | 是 | `Bearer <gateway-api-key>` |
| `Content-Type` | 是 | `application/json` |
| `X-Request-Id` | 否 | 租户内的账务去重键，不缓存响应，也不阻止重复调用上游 |
| `X-Agent-Id` / `X-Session-Id` | 否 | 同时提供时和租户 ID 组成能力模型亲和键，否则取系统消息和工具前缀，二者皆空时使用本次追踪 ID |
| `X-Canary` | 否 | `true` 时优先使用灰度池，灰度不可用时可回退稳定池 |

**响应头**

- `X-Trace-Id`：网关生成的链路追踪 ID。
- 成功响应中，若上游返回可用的请求号，网关通过 `X-Upstream-Request-Id` 返回。它与客户端请求号及网关追踪 ID 相互独立。

**主要请求字段**

| 字段 | 必填 | 说明 |
|------|------|------|
| `model` | 是 | 具名模型或能力模型别名，经控制面映射至上游渠道 |
| `messages` | 是 | 对话消息数组，透明透传 |
| `stream` | 否 | `true` 时返回 `text/event-stream` 流式响应；省略或 `false` 时按同步 JSON 处理 |
| `tools` | 否 | 顶层工具定义数组，透传上游并纳入 TPM 预扣估算（保留嵌套键序与数字精度） |
| `max_tokens` / `max_completion_tokens` | 否 | 输出上限，用于 TPM 预扣估算 |
| `stream_options` | 否 | 控制是否请求上游在流末尾返回 `usage` |

**代理行为约定**

- 禁用上游 `3xx` 重定向自动跟随。
- 同步响应上限为 `8 MiB`，超限时不转发残缺正文，返回 `HTTP 502` 并保留预扣写入待核对审计。
- 流式模式下仅在读到首个可转发的完整 SSE 数据事件后才提交 `HTTP 200` 响应头，避免提前提交导致无法切备。
- 上游 4xx 中，401、403、408、429 进入渠道失败处理。其余通常保留状态码和错误体，不计入熔断。流式错误体最多读取 64 KiB，同步仍受 8 MiB 上限约束。注入用量参数遇到 400 时可先在原渠道回退一次。

**错误响应格式与常见状态码**

```json
{
  "error": {
    "code": "invalid_api_key",
    "message": "..."
  }
}
```

| 状态码 | 场景 |
|--------|------|
| `400` | 请求体超出 8 MiB、JSON 非法、缺少模型或消息 |
| `401` | 缺失或无效的 Gateway API Key |
| `403` | Key 已禁用或无权访问具名模型 |
| `402` | 账户实时余额 `<= 0`（尚未预扣 RPM/TPM） |
| `404` | 找不到当前租户可用的模型映射 |
| `429` | RPM/TPM 滑动窗口超限，附带 `Retry-After` |
| `502` | 上游异常、同步响应超 `8 MiB` 或不可恢复错误 |
| `503` | 无可用健康渠道或限流/依赖暂不可用（无路由场景已回滚预扣） |

## 2. Admin 控制面接口（默认 `:8081`）

Admin 提供租户、部门、用户、API Key、渠道与上游 Key、模型映射、能力模型、四档定价、限流/访问策略组、余额充值、请求日志、用量/缓存统计与 Lookup 下拉等 REST API，完整契约见 [openapi.yaml](openapi.yaml)。

健康检查：`GET /actuator/health`。Admin 不提供推理转发或 SSE 代理。

## 3. Billing 计费面（默认 `:8082`）

- 消费 Kafka `ark.billing.events` 主题中的可结算计费事件，不对外提供推理 API。
- 健康检查：`GET /actuator/health`。

## 4. 服务归属速查

| 能力 | 归属组件 |
|------|----------|
| SSE/同步代理、首事件探测、熔断与 failover | **Go Gateway** |
| 租户 / Key / 渠道 / 定价 CRUD 与热更新广播 | **Java Admin** |
| Kafka 消费、批次位移封存、三态扣费与账本归档 | **Java Billing** |
| 限流窗口、余额快照、幂等凭据、配置 Pub/Sub | **Redis** |
| 租户、配置、计费事件明细、汇总账本与审计日志 | **MySQL** |
