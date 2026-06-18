import { deleteRaw, getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  CreateDepartmentRequest,
  DepartmentResponse,
  UpdateDepartmentRequest,
} from '@/types/entities'

export function listDepartments(params: {
  tenantId?: number
  parentId?: number
  keyword?: string
  status?: number
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<DepartmentResponse>>('/departments', params)
}

export function getDepartment(id: number) {
  return getRaw<DepartmentResponse>(`/departments/${id}`)
}

export function createDepartment(data: CreateDepartmentRequest) {
  return postRaw<DepartmentResponse>('/departments', data)
}

export function updateDepartment(id: number, data: UpdateDepartmentRequest) {
  return putRaw<DepartmentResponse>(`/departments/${id}`, data)
}

export function deleteDepartment(id: number) {
  return deleteRaw<void>(`/departments/${id}`)
}
