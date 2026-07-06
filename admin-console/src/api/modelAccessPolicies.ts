import { getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  ApiKeyResponse,
  CreateModelAccessPolicyRequest,
  ModelAccessPolicyResponse,
  UpdateModelAccessPolicyRequest,
} from '@/types/entities'

export function listModelAccessPolicies(params: {
  tenantId?: number
  keyword?: string
  isEnabled?: number
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<ModelAccessPolicyResponse>>('/model-access-policies', params)
}

export function getModelAccessPolicy(id: number) {
  return getRaw<ModelAccessPolicyResponse>(`/model-access-policies/${id}`)
}

export function createModelAccessPolicy(data: CreateModelAccessPolicyRequest) {
  return postRaw<ModelAccessPolicyResponse>('/model-access-policies', data)
}

export function updateModelAccessPolicy(id: number, data: UpdateModelAccessPolicyRequest) {
  return putRaw<ModelAccessPolicyResponse>(`/model-access-policies/${id}`, data)
}

export function listModelAccessPolicyKeys(id: number) {
  return getRaw<ApiKeyResponse[]>(`/model-access-policies/${id}/keys`)
}
