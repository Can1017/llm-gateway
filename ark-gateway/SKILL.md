---
name: ark-gateway
description: >-
  Governs coding for the enterprise internal MaaS Gateway (Go data plane, Java
  admin/billing). Use when implementing, refactoring, reviewing, or planning
  gateway, SSE proxy, API key auth, rate limiting, circuit breaker, failover,
  Kafka billing, Redis quota, or any code in this repository aligned with
  PROJECT_FINAL_PLAN.md.
---

# Enterprise MaaS Gateway — Agent Rules

## Source of Truth

Before non-trivial changes, read [PROJECT_FINAL_PLAN.md](PROJECT_FINAL_PLAN.md).

- **Authoritative**: `PROJECT_FINAL_PLAN.md`
- **Agent Governance**: `AGENT_GOVERNANCE.md`（DeerFlow 融合、Agent 流量治理、在途预算熔断）
- **Historical / draft**: `PROJECT_DESIGN.md`
- **MVP reference only**: `day10-sse.go`, `gateway_config.go`, `store/`

If docs conflict, follow `PROJECT_FINAL_PLAN.md`.

## Project Identity

This is an **internal enterprise MaaS Gateway**, not a public API marketplace or Chat UI.

Core value:

1. Employees use **Gateway API Keys**; upstream keys never leave the platform.
2. Governance is **per Gateway API Key**: auth, rate limit, quota, billing, audit.
3. **SSE hot path stays non-blocking**; billing and heavy I/O are async.
4. **Control plane / data plane / billing plane** stay separated.

## Service Boundaries (Do Not Blur)

| Service | Language | Owns |
|---------|----------|------|
| **Go Edge Gateway** | Go | Auth filter, rate limit, balance precheck, router, circuit breaker, SSE proxy, Kafka produce |
| **Java Control Admin** | Java | Tenant, user, API key CRUD, channel, rate policy, balance top-up, config publish |
| **Java Billing Engine** | Java | Kafka consume, ConcurrentHashMap aggregate (batch flush via double buffer), Redis Lua deduct, billing ledger |

**Forbidden cross-boundary moves:**

- Do not put CRUD admin APIs in Go Gateway.
- Do not put SSE forwarding in Java services.
- Do not sync MySQL billing writes on every SSE chunk in Gateway.
- Do not expose upstream provider keys to clients.

## Hot Path Rules (Go Gateway)

The request pipeline order is fixed:

```text
Auth → RateLimit → BalancePrecheck → Router/Canary → CircuitBreaker → SSE Proxy → Async BillingEvent
```

### SSE proxy invariants

Proxy architecture: **shared `failoverLoop` + two attempt functions** (`streamOnce` / `syncOnce`).

**Streaming (`streamOnce`):**

- Use line-based SSE read (`ReadString('\n')`), not blind `io.Copy`.
- Call `http.Flusher.Flush()` after each chunk write.
- Set `DisableCompression: true` on upstream HTTP transport.
- **Before first chunk reaches client**: no response body, no `WriteHeader(200)` for stream.
- On downstream disconnect: cancel upstream `context` immediately.
- Main goroutine: read upstream → write downstream → light stats only.
- Token counting / billing assembly: separate goroutine or post-stream, never block flush.

**Non-streaming (`syncOnce`):**

- Use `io.ReadAll` to read the complete upstream response body (non-streaming LLM APIs return a single JSON object).
- `stream` field in upstream request body is **transparent from the client** (do NOT force `true`).
- `Accept: application/json` header (not `text/event-stream`).
- Proxy upstream `Content-Type` and HTTP status code to the client.
- Extract token `usage` from the complete JSON response body (not from SSE `data:` lines).

### Failover invariants

**Streaming requests:**
- **Only first-chunk timeout** triggers seamless failover in Alpha.
- Flow: close current upstream → pick next CLOSED channel → re-probe → then start client SSE.
- Do **not** retry same upstream with full timeout again.
- Do **not** promise mid-stream seamless resume in Alpha (content already sent is irreversible).

**Non-streaming requests:**
- **HTTP 4xx/5xx, TCP connection failure, or read timeout** triggers failover.
- Flow: close current upstream → pick next CLOSED channel → retry with new upstream.
- Upstream response is fully read before proxying to client — no partial content risk.

**Both modes:**
- Shared `failoverLoop`: resolveRoute (with exclude list) → try (streamOnce / syncOnce) → circuit callback → up to 8 attempts.
- Log failover to console + `failover_events`; carry `failover` in Kafka BillingEvent for Billing Engine to persist `request_log`.

### Circuit breaker

- Per-channel state: `CLOSED → OPEN → HALF_OPEN → CLOSED`.
- OPEN channels are skipped by router; recovery via cooldown + health probe + one real request in HALF_OPEN.
- Phase 1: in-process memory is acceptable; do not block hot path on probe.

## Auth & Keys

- Client auth: `Authorization: Bearer <gateway-api-key>` (OpenAI style).
- Store **key hash** in MySQL; plaintext shown once at creation.
- Logs use **key_prefix** only; never log full keys.
- Upstream keys: server-side only, encrypted at rest in production.

## Rate Limit & Quota

- Dimensions: RPM, TPM, daily request, daily token; all scoped to **api_key_id**.
- Two-phase TPM:
  1. **Pre-deduct** (before upstream): estimate tokens via `messagesJSONLen / 4`, ZADD to window with `{nowMs}:{randomSuffix}:{estimatedTokens}` member.
  2. **Reconcile** (after stream): locate the member by `randomSuffix`, ZREM old → ZADD new with `{nowMs}:{randomSuffix}:{actualTokens}` from upstream `usage`.
  - The `randomSuffix` ties the two phases together; if the member already expired from the sliding window, reconcile is a no-op.
- Use **Redis Lua** for atomic check-and-deduct across Gateway replicas.
- Reject before upstream call: `429` + `Retry-After` for rate limit; `402` (or agreed code) for balance.
- RPM is always exact (counts requests, not tokens) — no reconcile needed.

Redis key prefix (do not invent new patterns without updating docs):

```text
auth:apikey:{hash}
rate:apikey:{apiKeyId}:rpm
rate:apikey:{apiKeyId}:tpm
quota:apikey:{apiKeyId}:daily_req
quota:apikey:{apiKeyId}:daily_tok
balance:tenant:{tenantId}
balance:user:{userId}
config:version
config:channel:{channelId}
config:model:mappings:{gatewayModelName}
config:model:price:{modelName}:{channelId}
```

## Async Billing

### Gateway side

- Gateway emits `BillingEvent` **after stream ends** (success or terminal failure with usage). Event carries `billingScope` + `userId` + `promptCacheHitTokens` / `promptCacheMissTokens` / `promptCacheWriteTokens` alongside `apiKeyId`.
  - Gateway sets `costUnits = 0` — it never calculates cost. It only reports raw token counts.
  - Produce to Kafka round-robin (no partition key). Do not couple Producer to Consumer aggregation logic.

### Billing Engine side

**Aggregation key** (`AggregateKey`): `(tenantId, apiKeyId, modelName, channelId, dateHour)`. `dateHour` is UTC hour bucket `"2026-07-06T14"`. `billingScope` is NOT part of the key — it's statically bound to apiKeyId.

**Window accumulator** (`WindowAccumulator`):
- Four `AtomicLong` fields: `promptCacheHitTokens`, `promptCacheMissTokens`, `promptCacheWriteTokens`, `completionTokens`
- `AtomicLong requestCount` — merged count per hour-key
- `Set<String> eventIds` — for idempotency dedup in Redis Lua
- `volatile long lastFlushTimeMillis` — for time-triggered flush

**Shared accumulator map**: Single `ConcurrentHashMap<AggregateKey, WindowAccumulator>` shared across ALL consumer threads. `AtomicLong.addAndGet` (CAS) merges concurrent events for the same key without locks.

**Double-buffer swap** (the critical mechanism):
1. On flush trigger, atomically swap: `snapshot = activeMap; activeMap = new ConcurrentHashMap<>()`.
2. Process snapshot asynchronously — iterate snapshot → snap each accumulator → compute `costUnits` from latest `model_price` cache → batch Redis Lua deduct → batch MySQL INSERT ledger → commit Kafka offset.
3. Never call `clear()` while iterating — swap prevents data loss from concurrent writes.

**Flush triggers** (any one fires):
- **Time**: any accumulator's `lastFlushTime` > 5 seconds ago (checked by scheduled thread every 1s)
- **Size**: `activeMap.size()` ≥ 1000 distinct aggregate keys
- **Backlog**: pending event count ≥ 10000

**Cost computation** (at flush time, not at consume time):
```java
cost = (hitTokens × pricePer1m.hit     / 1_000_000)
     + (missTokens × pricePer1m.miss   / 1_000_000)
     + (writeTokens × pricePer1m.write / 1_000_000)
     + (completionTokens × pricePer1m.completion / 1_000_000);
```
Pricing is read from Redis `config:model:price:{modelName}:{channelId}` cache, always using latest price at flush time.

**Batch Redis Lua deduct** (`batch_deduct.lua`):
- Single Lua script processes one batch per call
- Four ARGV per row: `{entityType, entityId, amount, eventId}`
- Idempotency guard: `balance:power:{entityType}:{entityId}:{eventId}` (SETEX 7-day TTL). If key exists → skip deduct.
- Deducts `balance:{entityType}:{entityId}` atomically.

**Batch MySQL INSERT**: `INSERT INTO billing_ledger (...) VALUES (...), (...), (...)` — one multi-row SQL per flush batch.

**Kafka offset commit**: Only after Redis deduct AND MySQL INSERT both succeed. At-least-once semantics: replay is safe because `balance:power:{eventId}` blocks double-deduction and `ledger_no` UNIQUE prevents double-insert.

**Graceful shutdown**: Pause consumer → flush remaining activeMap → commit offset → close.

**Phase 2 upgrade path**: If GC pressure or allocation rate proves problematic under load testing, replace `ConcurrentHashMap` with Disruptor RingBuffer + object-pooled `AggregateKey` / `WindowAccumulator`. Aggregation and flush logic remain unchanged — only the buffer medium changes.

## Observability & Admin Analytics (Phase 3)

**Data sources (already written, need query APIs only):**

| Table | Written by | Query dimensions |
|---|---|---|
| `billing_ledger` | Billing Engine (aggregate flush) | tenant/api_key/model/channel/hour: cost, tokens, cache-hit rate, request count |
| `request_log` | Billing Engine (batch from Kafka BillingEvent) | tenant/api_key/model/channel/status: TTFB, duration, tokens, HTTP status, failover flag — **Go Gateway 严禁直写** |
| `failover_event` | Gateway (failoverLoop) | channel/trigger_reason: count, success rate, avg TTFB |

**Admin REST APIs to add:**

```
GET  /api/stats/tenants/{id}/usage           — token/cost aggregation by model/user/department/channel/date
GET  /api/stats/tenants/{id}/cache-hit-rate  — prompt cache hit % by model/user/department
GET  /api/request-logs                       — paginated request audit log
GET  /api/request-logs/{trace_id}            — single request detail
GET  /api/failover-events                    — paginated failover audit log
GET  /api/failover-events/summary            — per-channel failover KPIs
GET  /api/billing/summary                    — overview: total cost, tokens, requests, active keys, top models/users, daily trend
```

**Permission model:**

- `SUPER_ADMIN`: cross-tenant query on all endpoints
- `TENANT_ADMIN`: only their own tenant on stats / request-logs / billing; no access to failover-events
- All queries are read-only MySQL — no impact on Gateway hot path

**Cache-hit rate formula:**
```
cacheHitPct = prompt_cache_hit_tokens / (cacheHit + cacheMiss + cacheWrite) × 100%
```
Used to optimize enterprise prompt engineering — low-hit departments get targeted optimization.

**BI Agent integration:**
These REST APIs become MCP Tools for the Agent (see `AGENT_INTEGRATION_PLAN.md`):
- `query_cost_breakdown` → `GET /api/stats/{id}/usage`
- `query_usage_trend` → `GET /api/stats/{id}/usage?group_by=date`
- `query_budget_status` → `GET /api/billing/summary` + budget config
- `detect_anomalies` → `GET /api/failover-events/summary` + `GET /api/request-logs` error rate aggregation

No new data collection needed — all three tables are already being written by Gateway and Billing Engine.

## Code Placement

### Target Go layout (migrate from MVP, do not grow monolith)

```text
gateway/
  internal/auth
  internal/ratelimit
  internal/router
  internal/circuitbreaker
  internal/proxy/sse
  internal/billing
  internal/config
  internal/observability
```

### MVP files

- `day10-sse.go` is **experiment / regression reference**, not the production main.
- When extracting a validated pattern from MVP, move it into `gateway/internal/...` and add a test.
- Do not keep adding production features only to `day10-sse.go`.

## Implementation Workflow

When asked to implement a feature:

1. **Classify** which plane it belongs to (Gateway / Admin / Billing).
2. **Check** `PROJECT_FINAL_PLAN.md` Day plan — stay in Alpha scope unless user expands.
3. **Minimize diff** — match existing naming, error shapes, config style.
4. **Preserve hot path** — no new blocking I/O in SSE loop.
5. **Add observability** — trace_id, upstream channel, failover flag, token fields.
6. **Verify** — `go build` for Go; note migration SQL if schema changes.

## Out of Scope (Alpha Unless Explicitly Requested)

- Chat web UI
- Mid-stream cross-upstream resume
- ClickHouse / K8s / Prometheus (post-Alpha)
- Full OpenAI API surface (models list, embeddings, images) beyond agreed endpoints
- Replacing all new-api features
- Storing Gateway key plaintext in DB

## API Surface (Phase 1)

**Gateway (client-facing):**

```text
POST /v1/chat/completions   # stream=true primary path
```

**Admin (internal):**

```text
POST   /api/tenants
POST   /api/tenants/{id}/keys
PUT    /api/keys/{id}/ratelimit
POST   /api/tenants/{id}/balance
PUT    /api/channels/{id}/weight
```

Prefer OpenAI-compatible request/response bodies; gateway translates only where necessary.

## Error & Audit Conventions

Audit every `/v1/chat/completions` call with at least:

`trace_id`, `api_key_id`, `model`, `upstream_source`, `failover`, `status`, `error_code`, `http_status`, token counts, `ttfb_ms`, `duration_ms`.

Standard client error JSON shape (align with OpenAI where possible):

```json
{"error":{"code":"invalid_api_key","message":"..."}}
```

## Testing Expectations

For Gateway changes, provide or update:

- `curl.exe` / PowerShell script under `scripts/` for SSE (`-N`, `Authorization: Bearer`)
- Failover demo: shorten first-chunk timeout or mock slow primary
- Rate limit: concurrent requests showing `429`

Run build after Go changes:

```bash
go build ./...
```

If only MVP files compile in this repo, build the touched packages explicitly.

## Anti-Patterns (Reject in Review)

| Anti-pattern | Why |
|--------------|-----|
| Username header instead of Bearer Gateway key | Breaks OpenAI compatibility |
| Sync MySQL insert per SSE line | Blocks hot path |
| `io.Copy` for SSE | Breaks flush / first-chunk probe |
| Failover after bytes sent to client | Client sees garbled stream |
| Same-upstream full-timeout retry | Doubles user wait |
| Java service holding long-lived SSE | Wrong runtime for C10K streams |
| New Redis key namespaces without doc update | Ops confusion |
| Growing `day10-sse.go` without modular extract | Blocks production structure |

## When Unsure

1. Re-read [PROJECT_FINAL_PLAN.md](PROJECT_FINAL_PLAN.md) §6 (关键技术决策).
2. Prefer **fail closed** on auth/rate limit/balance.
3. Prefer **fast failover** over **slow retry** on first-chunk timeout.
4. Ask user before expanding Alpha scope (ClickHouse, K8s, full protocol parity).

## Additional Reference

- Module details, 15-day plan, entity list: [reference.md](reference.md)
