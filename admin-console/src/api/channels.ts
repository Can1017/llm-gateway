import { deleteRaw, getRaw, postRaw, putRaw } from './client'
import type { PageResult } from '@/types/api'
import type {
  ChannelResponse,
  CreateChannelRequest,
  UpdateChannelRequest,
} from '@/types/entities'

export function listChannels(params: {
  provider?: string
  status?: number
  priority?: number
  pageNo?: number
  pageSize?: number
}) {
  return getRaw<PageResult<ChannelResponse>>('/channels', params)
}

export function getChannel(id: number) {
  return getRaw<ChannelResponse>(`/channels/${id}`)
}

export function createChannel(data: CreateChannelRequest) {
  return postRaw<ChannelResponse>('/channels', data)
}

export function updateChannel(id: number, data: UpdateChannelRequest) {
  return putRaw<ChannelResponse>(`/channels/${id}`, data)
}

export function deleteChannel(id: number) {
  return deleteRaw<void>(`/channels/${id}`)
}
