# Admin Console — API Reference

> 源码权威：`admin/src/main/java/com/arkgateway/admin/controller/` 与各 `dto/` package。  
> 本文供前端快速对照；若与代码冲突，以 Java 为准。

**Base URL（dev）**：Vite proxy `/api` → `http://localhost:8081/api`

**公共响应**：`ApiResponse<T> { success, data, message }`  
**分页**：`PageResult<T> { total, pageNo, pageSize, records }`

---

## Auth

| Method | Path | Body | Response `data` |
|--------|------|------|-----------------|
| POST | `/admin/auth/login` | `LoginRequest { username, password }` | `LoginResponse { token, adminUserId, username, role, tenantId }` |

无需 Bearer。其余 `/api/**` 均需 JWT。

---

## Tenants — `@RequireRole(SUPER_ADMIN)`

| Method | Path | 说明 |
|--------|------|------|
| POST | `/tenants` | `CreateTenantRequest` |
| GET | `/tenants/{id}` | |
| GET | `/tenants` | Query: `keyword`, `status`, `pageNo`, `pageSize` |
| PUT | `/tenants/{id}` | `UpdateTenantRequest` |
| DELETE | `/tenants/{id}` | |

**TenantResponse**：`id, code, name, contactEmail, manager, status, createdAt, updatedAt`

---

## Tenant Balance

| Method | Path | 角色 | 说明 |
|--------|------|------|------|
| GET | `/tenants/{tenantId}/balance` | SUPER + TENANT | |
| POST | `/tenants/{tenantId}/balance` | SUPER | `BalanceTopUpRequest { amount }` |

**BalanceResponse**：`entityType, entityId, balanceUnits, updatedAt`

---

## Gateway API Keys — `@RequireRole(SUPER_ADMIN, TENANT_ADMIN)`

| Method | Path | 说明 |
|--------|------|------|
| POST | `/tenants/{tenantId}/keys` | `CreateApiKeyRequest` → **`CreateApiKeyResult { apiKey, plaintextKey }`** |
| GET | `/keys/{id}` | |
| PUT | `/keys/{id}/disable` | |
| GET | `/keys/{id}/ratelimit` | |
| PUT | `/keys/{id}/ratelimit` | `UpdateApiKeyRateLimitRequest` |

**ApiKeyResponse**：含 `id, tenantId, name, keyPrefix, status, billingScope, userId, ...`（以源码为准）  
**ApiKeyRateLimitResponse**：RPM/TPM/日限额字段（见 `UpdateApiKeyRateLimitRequest`）

---

## Internal Users — `@RequireRole(SUPER_ADMIN, TENANT_ADMIN)`

| Method | Path | Query |
|--------|------|-------|
| POST | `/users` | |
| GET | `/users/{id}` | |
| GET | `/users` | `tenantId`, `keyword`, `status`, `pageNo`, `pageSize` |
| PUT | `/users/{id}` | |
| DELETE | `/users/{id}` | |

**InternalUserResponse**：`id, tenantId, departmentId, username, displayName, userType, status, ...`

---

## Departments — `@RequireRole(SUPER_ADMIN, TENANT_ADMIN)`

| Method | Path | Query |
|--------|------|-------|
| POST | `/departments` | |
| GET | `/departments/{id}` | |
| GET | `/departments` | `tenantId`, `keyword`, `status`, `pageNo`, `pageSize` |
| PUT | `/departments/{id}` | |
| DELETE | `/departments/{id}` | |

---

## User Balance — `@RequireRole(SUPER_ADMIN, TENANT_ADMIN)`

| Method | Path | 说明 |
|--------|------|------|
| GET | `/users/{userId}/balance` | |
| POST | `/users/{userId}/balance` | `BalanceTopUpRequest` |

---

## Channels — `@RequireRole(SUPER_ADMIN)`

| Method | Path | Query |
|--------|------|-------|
| POST | `/channels` | |
| GET | `/channels/{id}` | |
| GET | `/channels` | `keyword`, `status`, `pageNo`, `pageSize` |
| PUT | `/channels/{id}` | |
| DELETE | `/channels/{id}` | |

**ChannelResponse**：`id, name, provider, baseUrl, weight, priority, firstChunkTimeoutMs, connectTimeoutMs, readTimeoutMs, healthCheckPath, status, createdAt, updatedAt`

---

## Channel API Keys — `@RequireRole(SUPER_ADMIN)`

| Method | Path | 说明 |
|--------|------|------|
| POST | `/channels/{channelId}/keys` | `CreateChannelApiKeyRequest` |
| GET | `/channels/{channelId}/keys` | 列表 |
| PUT | `/channels/{channelId}/keys/{id}/rotate` | `RotateChannelApiKeyRequest`（若有 body） |
| PUT | `/channels/{channelId}/keys/{id}/revoke` | |

上游 Key 明文仅在创建/轮换响应中出现；前端勿持久化。

---

## Model Mappings — `@RequireRole(SUPER_ADMIN)`

| Method | Path | Query |
|--------|------|-------|
| POST | `/model-mappings` | |
| GET | `/model-mappings/{id}` | |
| GET | `/model-mappings` | `gatewayModelName`, `channelId`, `status`, `pageNo`, `pageSize` |
| PUT | `/model-mappings/{id}` | |
| DELETE | `/model-mappings/{id}` | |

---

## Model Prices — `@RequireRole(SUPER_ADMIN)`

| Method | Path | Query |
|--------|------|-------|
| POST | `/model-prices` | |
| GET | `/model-prices/{id}` | |
| GET | `/model-prices` | `modelName`, `channelId`, `status`, `pageNo`, `pageSize` |
| PUT | `/model-prices/{id}` | |

**ModelPriceResponse**：

```text
id, modelName, channelId,
promptPricePer1m,              // cache miss 档
promptPriceCacheHitPer1m,
promptPriceCacheWritePer1m,
completionPricePer1m,
currency, status, createdAt, updatedAt
```

定价按 `(modelName, channelId)` 维度；与 Billing 四档 token 对齐。

---

## Admin Users — `@RequireRole(SUPER_ADMIN)`

| Method | Path | Query |
|--------|------|-------|
| POST | `/admin/users` | |
| GET | `/admin/users/{id}` | |
| GET | `/admin/users` | `keyword`, `role`, `status`, `pageNo`, `pageSize` |
| PUT | `/admin/users/{id}` | |
| DELETE | `/admin/users/{id}` | |

**AdminUserResponse**：`id, username, role, tenantId, status, ...`

---

## Health（无需登录）

Admin 应用另有 Actuator / HealthController（非 `/api/**` 拦截范围），前端一般不需要对接。

---

## Error Handling

| HTTP | 典型 `message` | 前端行为 |
|------|----------------|----------|
| 400 | validation 字段拼接 | 表单旁提示 |
| 401 | `missing_token`, `session_expired` | 跳转登录 |
| 403 | `Insufficient admin role` | Toast + 隐藏无权限操作 |
| 500 | `internal server error` | Toast |

`AdminException` 的 `code` 在 body 的 `message` 中不一定单独返回；以 HTTP status + `message` 为准。

---

## Default Local Credentials

| 用户 | 密码 | 角色 |
|------|------|------|
| `admin` | `password123` | SUPER_ADMIN |

见 `docker/mysql/init.sql` 注释。
