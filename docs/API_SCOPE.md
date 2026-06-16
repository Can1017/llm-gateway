# OpenAI 兼容接口范围（Alpha Phase 1）

> 权威来源：[PROJECT_FINAL_PLAN.md](../ark-gateway/PROJECT_FINAL_PLAN.md) §3.1.2、§7 Day 1

## 设计原则

- 对调用方尽量保持 **OpenAI SDK / HTTP 兼容**，降低内部接入成本。
- Gateway 只做必要字段解析与治理；`messages` 等核心字段 **透明透传**。
- Alpha 阶段不追求完整 OpenAI API 表面，只覆盖企业内部 MaaS 热路径所需端点。

## Gateway 对外接口（客户端）

| 方法 | 路径 | 说明 | Alpha 状态 |
|------|------|------|------------|
| `POST` | `/v1/chat/completions` | 对话补全，支持 `stream=true` / 非流式 | Day 4 起实现 |
| — | 其他 OpenAI 端点 | `models`、`embeddings`、`images` 等 | **不在 Alpha 范围** |

### `POST /v1/chat/completions`

**鉴权**

```http
Authorization: Bearer <gateway-api-key>
Content-Type: application/json
```

**请求体（Phase 1 关注字段）**

| 字段 | 必填 | 说明 |
|------|------|------|
| `model` | 是 | 对外模型名；经 Admin 配置的 `model_mappings` 映射到上游 |
| `messages` | 是 | 对话消息数组，透明透传 |
| `stream` | 否 | `true` 时返回 SSE；Alpha 热路径优先支持流式 |

**Phase 1 暂不保证的行为**

- Function Calling / Tool Calling 完整语义（后续透传测试）
- 多模态字段（图片、音频等）
- 与 OpenAI 100% 字段级 parity

**错误响应形状（对齐 OpenAI 风格）**

```json
{
  "error": {
    "code": "invalid_api_key",
    "message": "..."
  }
}
```

常见 HTTP 状态：

| 状态码 | 场景 |
|--------|------|
| `401` | 缺失/无效/已禁用 Gateway Key |
| `402` | 余额不足（业务约定） |
| `429` | RPM/TPM/日额度超限，含 `Retry-After` |
| `502` / `503` | 上游不可用且 failover 失败 |

## Admin 对内接口（控制面）

| 方法 | 路径 | 说明 | Alpha 状态 |
|------|------|------|------------|
| `POST` | `/api/tenants` | 创建租户 | Day 3 |
| `POST` | `/api/tenants/{id}/keys` | 创建 Gateway Key（明文仅返回一次） | Day 3 |
| `PUT` | `/api/keys/{id}/ratelimit` | 更新 Key 限流策略 | 后续 |
| `POST` | `/api/tenants/{id}/balance` | 余额充值 | 后续 |
| `PUT` | `/api/channels/{id}/weight` | 渠道权重 | 后续 |

Admin **不** 暴露 SSE 或 OpenAI 兼容推理接口。

## Billing 面（无对外 REST）

- 消费 Kafka `ark.billing.events` 主题中的 `BillingEvent`。
- 不对外提供 OpenAI 兼容 API。
- Day 1 仅提供 `/health` 与 Actuator 健康检查。

## 服务边界（禁止混淆）

| 能力 | 归属 |
|------|------|
| SSE 转发、首包探测、failover | **Go Gateway** |
| 租户 / Key / 渠道 CRUD | **Java Admin** |
| Kafka 消费、聚合扣费、账单流水 | **Java Billing** |
| 限流桶、余额快照、配置 Pub/Sub | **Redis** |
| 事实源（租户、Key、账单） | **MySQL** |

## 参考

- 完整架构与 15 天计划：[PROJECT_FINAL_PLAN.md](../ark-gateway/PROJECT_FINAL_PLAN.md)
- 实现规范：[SKILL.md](../ark-gateway/SKILL.md)
