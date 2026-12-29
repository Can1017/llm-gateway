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
| `GET` | `/metrics` | Prometheus 指标导出 |

其余 OpenAI 端点（如 `/v1/embeddings`、`/v1/images/*`、`/v1/audio/*`）当前未在本网关实现。

### `POST /v1/chat/completions`

**请求头**

| 请求头 | 必填 | 说明 |
|--------|------|------|
| `Authorization` | 是 | `Bearer <gateway-api-key>` |
| `Content-Type` | 是 | `application/json` |
| `X-Request-Id` | 否 | 客户端幂等请求号（仅在租户命名空间内生效） |
| `X-Agent-Id` / `X-Session-Id` | 否 | 能力模型一致性哈希亲和路由提示键 |

**响应头**

- `X-Trace-Id`：网关生成的链路追踪 ID。
- 上游返回请求 ID 时予以保留透传，便于与供应商账单对账。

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
- 同步响应上限为 `8 MiB`，超限时拒绝返回 `HTTP 502` 并保留预扣写入待核对审计。
- 流式模式下仅在读到首个可转发的完整 SSE 数据事件后才提交 `HTTP 200` 响应头，避免提前提交导致无法切备。
- 上游不可重试的 `4xx` 错误原样透传状态码与错误体，不计入渠道熔断。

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
| `401` | 缺失、无效或已禁用的 Gateway API Key |
| `402` | 账户实时余额 `<= 0`（已自动回滚本次预扣的 RPM/TPM） |
| `404` | 请求模型无访问权限或未配置映射 |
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
