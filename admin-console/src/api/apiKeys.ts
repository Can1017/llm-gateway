import { getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type { ModelAccessTier } from '@/types/api'
import type {
  ApiKeyRateLimitResponse,
  ApiKeyResponse,
  CreateApiKeyRequest,
  CreateApiKeyResult,
  UpdateApiKeyRateLimitRequest,
  UpdateApiKeyRequest,
} from '@/types/entities'

export function createApiKey(tenantId: number, data: CreateApiKeyRequest) {
  return postRaw<CreateApiKeyResult>(`/tenants/${tenantId}/keys`, data)
}

export function listApiKeys(
  tenantId: number,
  params?: {
    modelAccessTier?: ModelAccessTier
    pageNo?: number
    pageSize?: number
  },
) {
  return getRaw<PageResult<ApiKeyResponse>>(`/tenants/${tenantId}/keys`, params)
}

export function getApiKey(id: number) {
  return getRaw<ApiKeyResponse>(`/keys/${id}`)
}

export function updateApiKey(id: number, data: UpdateApiKeyRequest) {
  return putRaw<ApiKeyResponse>(`/keys/${id}`, data)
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
