# Ark Gateway — Quick Reference

Condensed from `PROJECT_FINAL_PLAN.md` for implementation lookups.

## Architecture Diagram

```text
Client ──HTTP/SSE──► Go Edge Gateway ──Kafka──► Java Billing Engine
                           ▲
                           │ Redis Pub/Sub + cache
                           │
                    Java Control Admin ──► MySQL (source of truth)
```

## Go Gateway Filter Chain

```text
[1] Auth Filter          sync.Map cache → Redis/MySQL on miss → 401
[2] RateLimiter          Redis Lua RPM/TPM → 429 + Retry-After
[3] Balance Pre-Check    Redis balance snapshot → 402
[4] Canary Router        weight / X-Canary header
[5] SSE Proxy + CB       first-chunk probe → failover → stream
```

## SSE First-Chunk Probe (MVP-validated pattern)

```text
probeStart := before upstream Do()
select {
  case firstChunk:  → write client SSE
  case err:         → return (no failover unless timeout type)
  case timer:       → cancel upstream → failover if configured
  case ctx.Done():  → client cancelled
}
```

## Failover Event Schema (MySQL)

Table: `failover_events`

- `trace_id`, `api_key_id`, `api_key_prefix`
- `primary_upstream`, `fallback_upstream`
- `trigger_reason` = `first_chunk_timeout`
- `primary_elapsed_ms`, `failover_success`, `failover_ttfb_ms`, `error_message`

## Core MySQL Entities

| Table | Purpose |
|-------|---------|
| `tenants` | Organization |
| `users` | Employee / app account |
| `api_keys` | Gateway keys (hash only) |
| `api_key_rate_limits` | RPM, TPM, daily limits |
| `balances` | Tenant balance |
| `channels` | Upstream providers |
| `model_mappings` | External → upstream model |
| `request_logs` | Per-request audit |
| `failover_events` | Degradation audit |
| `billing_events` | Event archive |
| `billing_ledgers` | Deduction records |

## Kafka BillingEvent (minimum fields)

```json
{
  "eventId": "uuid",
  "tenantId": 1,
  "apiKeyId": 2,
  "userId": 5,
  "billingScope": "USER",
  "channelId": 1,
  "model": "deepseek-chat",
  "promptTokens": 128,
  "completionTokens": 512,
  "totalTokens": 640,
  "costUnits": 640,
  "requestId": "trace-id",
  "timestamp": 1717200000000
}
```

## 15-Day Alpha Milestones

| Day | Focus |
|-----|-------|
| 1 | Repo layout, Docker Compose |
| 2 | MySQL DDL + migrations |
| 3 | Admin: tenant + API key CRUD |
| 4 | Gateway: `/v1/chat/completions` |
| 5 | Auth cache |
| 6 | RPM limit |
| 7 | TPM + daily quota + balance precheck |
| 8 | SSE proxy core |
| 9 | First-chunk failover |
| 10 | Circuit breaker FSM |
| 11 | Health probe + weighted router |
| 12 | Kafka billing produce |
| 13 | Billing Engine consume + deduct |
| 14 | Config hot reload (Redis Pub/Sub) |
| 15 | Integration + load test |

## Tech Stack (locked)

| Component | Choice |
|-----------|--------|
| Edge Gateway | Go 1.22+, stdlib HTTP or Gin only if already adopted |
| Admin | Java 21, Spring Boot 3 |
| Billing | Java 21, Kafka, ConcurrentHashMap (double buffer batch flush), Redis Lua |
| Cache / rate / balance | Redis 7 |
| Config truth | MySQL 8 |
| Event bus | Kafka 3.x (`apache/kafka`) |

## MVP Files → Production Mapping

| MVP | Production target |
|-----|-------------------|
| `day10-sse.go` probe + forward | `gateway/internal/proxy/sse` |
| `parseGatewayAPIKey` | `gateway/internal/auth` |
| `store/redis.go` quota | `gateway/internal/ratelimit` |
| `failoverToBackup` | `gateway/internal/router` + `circuitbreaker` |
| `gateway.config.json` upstreams | Admin-managed channels + hot push |
| `store/mysql.go` request_logs | shared audit module |

## Config Hot Push Flow

```text
Admin updates MySQL → Redis PUBLISH gateway-config-sync
→ Gateway invalidates sync.Map entry → next request reloads
```

Message types: `APIKEY_UPDATED`, `APIKEY_DISABLED`, `CHANNEL_WEIGHT_UPDATED`
