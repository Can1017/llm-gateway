import { getRaw } from './client'

export interface BillingSummaryModelItem {
  modelName: string
  costCny: number
  sharePct: number
}

export interface BillingSummaryUserItem {
  userId: number | null
  displayName: string
  costCny: number
  sharePct: number
}

export interface BillingSummaryDailyTrendItem {
  date: string
  costCny: number
  tokens: number
}

export interface BillingSummaryResponse {
  totalCostCny: number
  totalTokens: number
  totalRequests: number
  activeKeys: number
  topModels: BillingSummaryModelItem[]
  topUsers: BillingSummaryUserItem[]
  dailyCostTrend: BillingSummaryDailyTrendItem[]
}

export function getBillingSummary(params: {
  tenant_id?: number
  start?: string
  end?: string
}) {
  return getRaw<BillingSummaryResponse>('/billing/summary', params)
}
