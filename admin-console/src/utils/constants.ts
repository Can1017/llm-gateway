export const ENTITY_STATUS = {
  ENABLED: 1,
  DISABLED: 2,
} as const

export const statusLabel = (status: number | null | undefined): string => {
  if (status === ENTITY_STATUS.ENABLED) return '启用'
  if (status === ENTITY_STATUS.DISABLED) return '禁用'
  return String(status ?? '-')
}

export const statusOptions = [
  { label: '启用', value: ENTITY_STATUS.ENABLED },
  { label: '禁用', value: ENTITY_STATUS.DISABLED },
]

export const entityStatusNameOptions = [
  { label: '启用', value: 'ENABLED' as const },
  { label: '禁用', value: 'DISABLED' as const },
]

export const adminRoleOptions = [
  { label: '超级管理员', value: 'SUPER_ADMIN' as const },
  { label: '租户管理员', value: 'TENANT_ADMIN' as const },
]

export const billingScopeOptions = [
  { label: '租户', value: 'TENANT' as const },
  { label: '用户', value: 'USER' as const },
]

export const userTypeOptions = [
  { label: '员工', value: 'EMPLOYEE' as const },
  { label: '应用', value: 'APPLICATION' as const },
]

export const modelAccessTierOptions = [
  { label: '命名 + 能力模型', value: 'NAMED_AND_CAPABILITY' as const },
  { label: '仅能力模型', value: 'CAPABILITY_ONLY' as const },
]

export const modelAccessTierLabel = (tier: string | null | undefined): string => {
  const found = modelAccessTierOptions.find((item) => item.value === tier)
  return found?.label ?? String(tier ?? '-')
}

export const modelTypeOptions = [
  { label: '命名模型 (NAMED)', value: 'NAMED' as const },
  { label: '能力模型 (CAPABILITY)', value: 'CAPABILITY' as const },
]

export const modelTypeLabel = (type: string | null | undefined): string => {
  const found = modelTypeOptions.find((item) => item.value === type)
  return found?.label ?? String(type ?? '-')
}

export const formatDateTime = (value: string | null | undefined): string => {
  if (!value) return '-'
  return value.replace('T', ' ').slice(0, 19)
}

/** 1 CNY = 100,000 micro-units (see docker/mysql/init.sql balance seed). */
export const formatBalanceCny = (units: number | null | undefined): string => {
  if (units == null) return '0.00'
  return (units / 100_000).toLocaleString('zh-CN', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })
}

export const formatModelList = (models: string[] | null | undefined): string => {
  if (!models?.length) return '-'
  return models.join(', ')
}

export const parseModelList = (text: string): string[] => {
  return text
    .split(/[\n,]/)
    .map((item) => item.trim())
    .filter(Boolean)
}
