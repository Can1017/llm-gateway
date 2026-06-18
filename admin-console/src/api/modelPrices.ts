import { getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  CreateModelPriceRequest,
  ModelPriceResponse,
  UpdateModelPriceRequest,
} from '@/types/entities'

export function listModelPrices(params: {
  modelName?: string
  channelId?: number
  status?: number
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<ModelPriceResponse>>('/model-prices', params)
}

export function getModelPrice(id: number) {
  return getRaw<ModelPriceResponse>(`/model-prices/${id}`)
}

export function createModelPrice(data: CreateModelPriceRequest) {
  return postRaw<ModelPriceResponse>('/model-prices', data)
}

export function updateModelPrice(id: number, data: UpdateModelPriceRequest) {
  return putRaw<ModelPriceResponse>(`/model-prices/${id}`, data)
}
