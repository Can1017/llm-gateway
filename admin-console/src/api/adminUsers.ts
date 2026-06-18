import { deleteRaw, getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  AdminUserResponse,
  CreateAdminUserRequest,
  UpdateAdminUserRequest,
} from '@/types/entities'

export function listAdminUsers(params: {
  tenantId?: number
  role?: string
  status?: number
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<AdminUserResponse>>('/admin/users', params)
}

export function getAdminUser(id: number) {
  return getRaw<AdminUserResponse>(`/admin/users/${id}`)
}

export function createAdminUser(data: CreateAdminUserRequest) {
  return postRaw<AdminUserResponse>('/admin/users', data)
}

export function updateAdminUser(id: number, data: UpdateAdminUserRequest) {
  return putRaw<AdminUserResponse>(`/admin/users/${id}`, data)
}

export function deleteAdminUser(id: number) {
  return deleteRaw<void>(`/admin/users/${id}`)
}
