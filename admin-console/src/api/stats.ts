import { getRaw } from './client'
import type { CacheHitRateGroupBy, UsageGroupBy } from '@/types/api'
import type { CacheHitRateItemResponse, UsageStatsItemResponse } from '@/types/entities'

export function getTenantUsage(
  tenantId: number,
  params: {
    start?: string
    end?: string
    group_by?: UsageGroupBy
  },
) {
  return getRaw<UsageStatsItemResponse[]>(`/stats/tenants/${tenantId}/usage`, params)
}

export function getTenantCacheHitRate(
  tenantId: number,
  params: {
    start?: string
    end?: string
    group_by?: CacheHitRateGroupBy
  },
) {
  return getRaw<CacheHitRateItemResponse[]>(`/stats/tenants/${tenantId}/cache-hit-rate`, params)
}
