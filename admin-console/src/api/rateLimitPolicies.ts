import { getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  ApiKeyResponse,
  CreateRateLimitPolicyRequest,
  RateLimitPolicyResponse,
  UpdateRateLimitPolicyRequest,
} from '@/types/entities'

export function listRateLimitPolicies(params: {
  tenantId?: number
  keyword?: string
  isEnabled?: number
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<RateLimitPolicyResponse>>('/rate-limit-policies', params)
}

export function getRateLimitPolicy(id: number) {
  return getRaw<RateLimitPolicyResponse>(`/rate-limit-policies/${id}`)
}

export function createRateLimitPolicy(data: CreateRateLimitPolicyRequest) {
  return postRaw<RateLimitPolicyResponse>('/rate-limit-policies', data)
}

export function updateRateLimitPolicy(id: number, data: UpdateRateLimitPolicyRequest) {
  return putRaw<RateLimitPolicyResponse>(`/rate-limit-policies/${id}`, data)
}

export function listRateLimitPolicyKeys(id: number) {
  return getRaw<ApiKeyResponse[]>(`/rate-limit-policies/${id}/keys`)
}
