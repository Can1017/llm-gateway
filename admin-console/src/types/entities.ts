import type { AdminRole, BillingScope, EntityStatusName, InternalUserType, ModelAccessTier, ModelType } from './api'

export interface LoginRequest {
  username: string
  password: string
}

export interface LoginResponse {
  token: string
  adminUserId: number
  username: string
  role: AdminRole
  tenantId: number | null
}

export interface TenantResponse {
  id: number
  code: string
  name: string
  contactEmail: string | null
  manager: string | null
  status: number
  createdAt: string
  updatedAt: string
}

export interface CreateTenantRequest {
  code: string
  name: string
  contactEmail?: string
  manager?: string
}

export interface UpdateTenantRequest {
  name?: string
  contactEmail?: string
  manager?: string
  status?: EntityStatusName
}

export interface BalanceResponse {
  entityType: string
  entityId: number
  balanceUnits: number
  frozenUnits: number
  currency: string
  updatedAt: string
}

export interface BalanceTopUpRequest {
  amountUnits: number
}

export interface LookupOption {
  id: number
  label: string
  description: string | null
}

export interface ApiKeyResponse {
  id: number
  tenantId: number
  departmentId: number | null
  userId: number | null
  billingScope: BillingScope
  name: string
  keyPrefix: string
  allowedModels: string | null
  modelAccessTier: ModelAccessTier
  rateLimitPolicyId: number | null
  modelAccessPolicyId: number | null
  status: number
  expiresAt: string | null
  createdAt: string
}

export interface CreateApiKeyRequest {
  name: string
  userId?: number
  departmentId?: number
  billingScope?: BillingScope
  rateLimitPolicyId?: number
  modelAccessPolicyId?: number
  modelAccessTier?: ModelAccessTier
  allowedModels?: string
  rpmLimit?: number
  tpmLimit?: number
  dailyReqLimit?: number
  dailyTokenLimit?: number
  concurrentLimit?: number
}

export interface CreateApiKeyResult {
  apiKey: ApiKeyResponse
  plaintextKey: string
}

export interface UpdateApiKeyRequest {
  modelAccessTier: ModelAccessTier
}

export interface ApiKeyRateLimitResponse {
  apiKeyId: number
  rpmLimit: number | null
  tpmLimit: number | null
  dailyReqLimit: number | null
  dailyTokenLimit: number | null
  concurrentLimit: number | null
  status: number
  updatedAt: string
}

export interface UpdateApiKeyRateLimitRequest {
  rpmLimit: number
  tpmLimit: number
  dailyReqLimit: number
  dailyTokenLimit: number
  concurrentLimit: number
  status: number
}

export interface InternalUserResponse {
  id: number
  tenantId: number
  departmentId: number | null
  username: string
  displayName: string | null
  email: string | null
  userType: InternalUserType
  status: number
  createdAt: string
  updatedAt: string
}

export interface CreateInternalUserRequest {
  tenantId?: number
  username: string
  displayName?: string
  email?: string
  userType: InternalUserType
  departmentId?: number
}

export interface UpdateInternalUserRequest {
  displayName?: string
  email?: string
  userType?: InternalUserType
  departmentId?: number
  status?: EntityStatusName
}

export interface DepartmentResponse {
  id: number
  tenantId: number
  parentId: number | null
  code: string
  name: string
  status: number
  createdAt: string
  updatedAt: string
}

export interface CreateDepartmentRequest {
  tenantId?: number
  parentId?: number
  code: string
  name: string
}

export interface UpdateDepartmentRequest {
  name?: string
  parentId?: number
  status?: EntityStatusName
}

export interface ChannelResponse {
  id: number
  name: string
  provider: string
  baseUrl: string
  weight: number
  priority: number
  firstChunkTimeoutMs: number
  connectTimeoutMs: number
  readTimeoutMs: number
  healthCheckPath: string | null
  status: number
  createdAt: string
  updatedAt: string
}

export interface CreateChannelRequest {
  name: string
  provider: string
  baseUrl: string
  weight: number
  priority: number
  firstChunkTimeoutMs: number
  connectTimeoutMs: number
  readTimeoutMs: number
  healthCheckPath?: string
  status?: EntityStatusName
}

export interface UpdateChannelRequest {
  name?: string
  provider?: string
  baseUrl?: string
  weight?: number
  priority?: number
  firstChunkTimeoutMs?: number
  connectTimeoutMs?: number
  readTimeoutMs?: number
  healthCheckPath?: string
  status?: EntityStatusName
}

export interface ChannelApiKeyResponse {
  id: number
  channelId: number
  name: string
  keyPrefix: string
  status: number
  expiresAt: string | null
  lastUsedAt: string | null
  createdAt: string
  updatedAt: string
}

export interface CreateChannelApiKeyRequest {
  name: string
  upstreamKey: string
  expiresAt?: string
}

export interface ModelMappingResponse {
  id: number
  tenantId: number | null
  gatewayModelName: string
  modelType: ModelType
  channelId: number
  upstreamModelName: string
  weight: number
  canaryPercent: number
  status: number
  createdAt: string
  updatedAt: string
}

export interface CreateModelMappingRequest {
  tenantId?: number
  gatewayModelName: string
  channelId: number
  upstreamModelName: string
  weight: number
  canaryPercent: number
  status?: EntityStatusName
  modelType?: ModelType
}

export interface UpdateModelMappingRequest {
  tenantId?: number
  gatewayModelName?: string
  channelId?: number
  upstreamModelName?: string
  weight?: number
  canaryPercent?: number
  status?: EntityStatusName
  modelType?: ModelType
}

export interface CapabilityChannelRouteResponse {
  mappingId: number
  channelId: number
  channelName: string | null
  upstreamModelName: string
  weight: number
  status: number
}

export interface HashRingChannelDistribution {
  channelId: number
  channelName: string | null
  weight: number
  vnodeCount: number
  ringSharePercent: number
}

export interface CapabilityModelResponse {
  gatewayModelName: string
  tenantId: number | null
  modelType: ModelType
  routes: CapabilityChannelRouteResponse[]
  hashRingDistribution: HashRingChannelDistribution[]
}

export interface CapabilityModelSummaryResponse {
  gatewayModelName: string
  tenantId: number | null
  routeCount: number
  totalWeight: number
}

export interface CapabilityChannelRouteRequest {
  mappingId?: number
  channelId: number
  upstreamModelName: string
  weight: number
}

export interface CreateCapabilityModelRequest {
  tenantId?: number
  gatewayModelName: string
  routes: CapabilityChannelRouteRequest[]
}

export interface UpdateCapabilityModelRequest {
  routes: CapabilityChannelRouteRequest[]
}

export interface ModelPriceResponse {
  id: number
  modelName: string
  channelId: number | null
  promptPricePer1m: number
  promptPriceCacheHitPer1m: number
  promptPriceCacheWritePer1m: number
  completionPricePer1m: number
  currency: string
  status: number
  createdAt: string
  updatedAt: string
}

export interface CreateModelPriceRequest {
  modelName: string
  channelId?: number | null
  promptPricePer1m: number
  promptPriceCacheHitPer1m: number
  promptPriceCacheWritePer1m: number
  completionPricePer1m: number
  currency?: string
  status?: EntityStatusName
}

export interface UpdateModelPriceRequest {
  modelName?: string
  channelId?: number
  promptPricePer1m?: number
  promptPriceCacheHitPer1m?: number
  promptPriceCacheWritePer1m?: number
  completionPricePer1m?: number
  currency?: string
  status?: EntityStatusName
}

export interface AdminUserResponse {
  id: number
  username: string
  role: AdminRole
  tenantId: number | null
  status: number
  lastLoginAt: string | null
  createdAt: string
  updatedAt: string
}

export interface CreateAdminUserRequest {
  username: string
  password: string
  role: AdminRole
  tenantId?: number
}

export interface UpdateAdminUserRequest {
  password?: string
  role?: AdminRole
  tenantId?: number
  status?: EntityStatusName
}

export interface RateLimitPolicyResponse {
  id: number
  tenantId: number
  name: string
  rpmLimit: number | null
  tpmLimit: number | null
  dailyReqLimit: number | null
  dailyTokLimit: number | null
  concurrentLimit: number | null
  isEnabled: number
  createdAt: string
  updatedAt: string
}

export interface CreateRateLimitPolicyRequest {
  tenantId: number
  name: string
  rpmLimit?: number
  tpmLimit?: number
  dailyReqLimit?: number
  dailyTokLimit?: number
  concurrentLimit?: number
  isEnabled?: number
}

export interface UpdateRateLimitPolicyRequest {
  name?: string
  rpmLimit?: number
  tpmLimit?: number
  dailyReqLimit?: number
  dailyTokLimit?: number
  concurrentLimit?: number
  isEnabled?: number
}

export interface ModelAccessPolicyResponse {
  id: number
  tenantId: number
  name: string
  allowedModels: string[]
  deniedModels: string[]
  isEnabled: number
  createdAt: string
  updatedAt: string
}

export interface CreateModelAccessPolicyRequest {
  tenantId: number
  name: string
  allowedModels: string[]
  deniedModels?: string[]
  isEnabled?: number
}

export interface UpdateModelAccessPolicyRequest {
  name?: string
  allowedModels?: string[]
  deniedModels?: string[]
  isEnabled?: number
}

export interface UsageStatsItemResponse {
  dimensionKey: string
  dimensionLabel: string
  totalTokens: number
  costUnits: number
  costCny: number
  requests: number
}

export interface CacheHitRateItemResponse {
  dimensionKey: string
  dimensionLabel: string
  cacheHitPct: number
  totalPromptTokens: number
  cacheHitTokens: number
  cacheMissTokens: number
  cacheWriteTokens: number
}

export interface RequestLogTokens {
  prompt: number
  completion: number
  total: number
}

export interface RequestLogResponse {
  traceId: string
  apiKeyId: number | null
  apiKeyPrefix: string | null
  modelName: string | null
  channelId: number | null
  channelName: string | null
  provider: string | null
  streaming: boolean
  failover: boolean
  tokens: RequestLogTokens
  httpStatus: number | null
  errorCode: string | null
  ttfbMs: number | null
  durationMs: number | null
  createdAt: string
}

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
