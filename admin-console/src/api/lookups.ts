import { getRaw } from './client'
import type { LookupOption } from '@/types/entities'
import { ENTITY_STATUS } from '@/utils/constants'

export function lookupTenants(params?: { keyword?: string; status?: number; limit?: number }) {
  return getRaw<LookupOption[]>('/lookups/tenants', params)
}

export function lookupChannels(params?: { status?: number; limit?: number }) {
  return getRaw<LookupOption[]>('/lookups/channels', params)
}

export function lookupUsers(params?: {
  tenantId?: number
  keyword?: string
  status?: number
  limit?: number
}) {
  return getRaw<LookupOption[]>('/lookups/users', params)
}

export function lookupDepartments(params?: {
  tenantId?: number
  keyword?: string
  status?: number
  limit?: number
}) {
  return getRaw<LookupOption[]>('/lookups/departments', params)
}

export function lookupRateLimitPolicies(params?: { tenantId?: number; status?: number; limit?: number }) {
  return getRaw<LookupOption[]>('/lookups/rate-limit-policies', params)
}

export function lookupModelAccessPolicies(params?: { tenantId?: number; status?: number; limit?: number }) {
  return getRaw<LookupOption[]>('/lookups/model-access-policies', params)
}

export function lookupApiKeys(params: { tenantId: number; keyword?: string; status?: number; limit?: number }) {
  return getRaw<LookupOption[]>('/lookups/api-keys', {
    status: ENTITY_STATUS.ENABLED,
    ...params,
  })
}

export function formatLookupLabel(item: LookupOption): string {
  if (item.description) {
    return `#${item.id} ${item.label} · ${item.description}`
  }
  return `#${item.id} ${item.label}`
}
