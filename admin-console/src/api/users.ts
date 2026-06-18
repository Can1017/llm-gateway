import { deleteRaw, getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  BalanceResponse,
  BalanceTopUpRequest,
  CreateInternalUserRequest,
  InternalUserResponse,
  UpdateInternalUserRequest,
} from '@/types/entities'

export function listUsers(params: {
  tenantId?: number
  departmentId?: number
  keyword?: string
  status?: number
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<InternalUserResponse>>('/users', params)
}

export function getUser(id: number) {
  return getRaw<InternalUserResponse>(`/users/${id}`)
}

export function createUser(data: CreateInternalUserRequest) {
  return postRaw<InternalUserResponse>('/users', data)
}

export function updateUser(id: number, data: UpdateInternalUserRequest) {
  return putRaw<InternalUserResponse>(`/users/${id}`, data)
}

export function deleteUser(id: number) {
  return deleteRaw<void>(`/users/${id}`)
}

export function getUserBalance(userId: number) {
  return getRaw<BalanceResponse>(`/users/${userId}/balance`)
}

export function topUpUserBalance(userId: number, data: BalanceTopUpRequest) {
  return postRaw<BalanceResponse>(`/users/${userId}/balance`, data)
}
