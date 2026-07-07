export interface ApiResponse<T> {
  success: boolean
  data: T | null
  message: string | null
}

export interface PageResult<T> {
  total: number
  pageNo: number
  pageSize: number
  records: T[]
}

export type AdminRole = 'SUPER_ADMIN' | 'TENANT_ADMIN'
export type EntityStatusName = 'ENABLED' | 'DISABLED'
export type BillingScope = 'TENANT' | 'USER'
export type InternalUserType = 'EMPLOYEE' | 'APPLICATION'
export type ModelAccessTier = 'NAMED_AND_CAPABILITY' | 'CAPABILITY_ONLY'
export type ModelType = 'NAMED' | 'CAPABILITY'
export type UsageGroupBy =
  | 'api_key'
  | 'user'
  | 'department'
  | 'model'
  | 'channel'
  | 'date'
  | 'hour'
export type CacheHitRateGroupBy = 'model' | 'user' | 'department'
