import { deleteRaw, getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  CreateModelMappingRequest,
  ModelMappingResponse,
  UpdateModelMappingRequest,
} from '@/types/entities'

export function listModelMappings(params: {
  tenantId?: number
  gatewayModelName?: string
  modelType?: string
  channelId?: number
  status?: number
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<ModelMappingResponse>>('/model-mappings', params)
}

export function getModelMapping(id: number) {
  return getRaw<ModelMappingResponse>(`/model-mappings/${id}`)
}

export function createModelMapping(data: CreateModelMappingRequest) {
  return postRaw<ModelMappingResponse>('/model-mappings', data)
}

export function updateModelMapping(id: number, data: UpdateModelMappingRequest) {
  return putRaw<ModelMappingResponse>(`/model-mappings/${id}`, data)
}

export function deleteModelMapping(id: number) {
  return deleteRaw<void>(`/model-mappings/${id}`)
}
