import { deleteRaw, getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  CreateTenantRequest,
  TenantResponse,
  UpdateTenantRequest,
  BalanceResponse,
  BalanceTopUpRequest,
} from '@/types/entities'

export function listTenants(params: {
  keyword?: string
  status?: number
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<TenantResponse>>('/tenants', params)
}

export function getTenant(id: number) {
  return getRaw<TenantResponse>(`/tenants/${id}`)
}

export function createTenant(data: CreateTenantRequest) {
  return postRaw<TenantResponse>('/tenants', data)
}

export function updateTenant(id: number, data: UpdateTenantRequest) {
  return putRaw<TenantResponse>(`/tenants/${id}`, data)
}

export function deleteTenant(id: number) {
  return deleteRaw<void>(`/tenants/${id}`)
}

export function getTenantBalance(tenantId: number) {
  return getRaw<BalanceResponse>(`/tenants/${tenantId}/balance`)
}

export function topUpTenantBalance(tenantId: number, data: BalanceTopUpRequest) {
  return postRaw<BalanceResponse>(`/tenants/${tenantId}/balance`, data)
}
