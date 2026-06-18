import { getRaw, postRaw, putRaw } from './client'
import type {
  ChannelApiKeyResponse,
  CreateChannelApiKeyRequest,
} from '@/types/entities'

export function listChannelKeys(channelId: number) {
  return getRaw<ChannelApiKeyResponse[]>(`/channels/${channelId}/keys`)
}

export function createChannelKey(channelId: number, data: CreateChannelApiKeyRequest) {
  return postRaw<ChannelApiKeyResponse>(`/channels/${channelId}/keys`, data)
}

export function rotateChannelKey(
  channelId: number,
  id: number,
  data: CreateChannelApiKeyRequest,
) {
  return putRaw<ChannelApiKeyResponse>(`/channels/${channelId}/keys/${id}/rotate`, data)
}

export function revokeChannelKey(channelId: number, id: number) {
  return putRaw<void>(`/channels/${channelId}/keys/${id}/revoke`)
}
