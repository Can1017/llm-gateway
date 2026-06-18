import { getRaw, postRaw, putRaw } from './client'
import type {
  ApiKeyRateLimitResponse,
  ApiKeyResponse,
  CreateApiKeyRequest,
  CreateApiKeyResult,
  UpdateApiKeyRateLimitRequest,
} from '@/types/entities'

export function createApiKey(tenantId: number, data: CreateApiKeyRequest) {
  return postRaw<CreateApiKeyResult>(`/tenants/${tenantId}/keys`, data)
}

export function getApiKey(id: number) {
  return getRaw<ApiKeyResponse>(`/keys/${id}`)
}

export function disableApiKey(id: number) {
  return putRaw<void>(`/keys/${id}/disable`)
}

export function getApiKeyRateLimit(id: number) {
  return getRaw<ApiKeyRateLimitResponse>(`/keys/${id}/ratelimit`)
}

export function updateApiKeyRateLimit(id: number, data: UpdateApiKeyRateLimitRequest) {
  return putRaw<ApiKeyRateLimitResponse>(`/keys/${id}/ratelimit`, data)
}
