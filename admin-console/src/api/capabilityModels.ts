import { deleteRaw, getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  CapabilityModelResponse,
  CapabilityModelSummaryResponse,
  CreateCapabilityModelRequest,
  UpdateCapabilityModelRequest,
} from '@/types/entities'

function encodeModelName(name: string): string {
  return encodeURIComponent(name)
}

export function listCapabilityModels(params: {
  tenantId?: number
  gatewayModelName?: string
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<CapabilityModelSummaryResponse>>('/capability-models', params)
}

export function getCapabilityModel(gatewayModelName: string) {
  return getRaw<CapabilityModelResponse>(`/capability-models/${encodeModelName(gatewayModelName)}`)
}

export function createCapabilityModel(data: CreateCapabilityModelRequest) {
  return postRaw<CapabilityModelResponse>('/capability-models', data)
}

export function updateCapabilityModel(gatewayModelName: string, data: UpdateCapabilityModelRequest) {
  return putRaw<CapabilityModelResponse>(`/capability-models/${encodeModelName(gatewayModelName)}`, data)
}

export function disableCapabilityModel(gatewayModelName: string) {
  return deleteRaw<void>(`/capability-models/${encodeModelName(gatewayModelName)}`)
}
