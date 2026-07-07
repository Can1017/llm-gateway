import { getRaw } from './client'
import type { PageResult } from '@/types/api'
import type { RequestLogResponse } from '@/types/entities'

export function listRequestLogs(params: {
  tenant_id?: number
  api_key_id?: number
  model?: string
  status?: number
  start?: string
  end?: string
  page?: number
  page_size?: number
}) {
  return getRaw<PageResult<RequestLogResponse>>('/request-logs', params)
}

export function getRequestLog(traceId: string) {
  return getRaw<RequestLogResponse>(`/request-logs/${encodeURIComponent(traceId)}`)
}
