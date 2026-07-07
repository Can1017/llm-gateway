<script setup lang="ts">
import {
  NButton,
  NCard,
  NDataTable,
  NDescriptions,
  NDescriptionsItem,
  NDivider,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NSelect,
  NSpace,
  NStatistic,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { h, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { createApiKey, listApiKeys } from '@/api/apiKeys'
import { listModelAccessPolicies } from '@/api/modelAccessPolicies'
import { listRateLimitPolicies } from '@/api/rateLimitPolicies'
import { getTenant, getTenantBalance, topUpTenantBalance } from '@/api/tenants'
import JsonPanel from '@/components/JsonPanel.vue'
import ApiKeySelect from '@/components/lookup/ApiKeySelect.vue'
import UserSelect from '@/components/lookup/UserSelect.vue'
import KeyRevealDialog from '@/components/KeyRevealDialog.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type {
  ApiKeyResponse,
  BalanceResponse,
  ModelAccessPolicyResponse,
  RateLimitPolicyResponse,
  TenantResponse,
} from '@/types/entities'
import {
  ENTITY_STATUS,
  billingScopeOptions,
  formatBalanceCny,
  formatDateTime,
  modelAccessTierLabel,
  modelAccessTierOptions,
} from '@/utils/constants'
import type { ModelAccessTier } from '@/types/api'

const route = useRoute()
const router = useRouter()
const message = useMessage()
const { setDebugData } = useDebugPanel()

const tenantId = Number(route.params.id)
const tenant = ref<TenantResponse | null>(null)
const balance = ref<BalanceResponse | null>(null)
const loading = ref(false)
const rateLimitPolicies = ref<RateLimitPolicyResponse[]>([])
const modelAccessPolicies = ref<ModelAccessPolicyResponse[]>([])

const topUpAmount = ref<number | null>(null)
const balanceLoading = ref(false)
const keyLookupId = ref<number | null>(null)
const showKeyDialog = ref(false)
const plaintextKey = ref('')

const keyForm = reactive({
  name: '',
  billingScope: 'TENANT' as 'TENANT' | 'USER',
  userId: null as number | null,
  modelAccessTier: 'CAPABILITY_ONLY' as ModelAccessTier,
  rateLimitPolicyId: null as number | null,
  modelAccessPolicyId: null as number | null,
  allowedModels: '',
  rpmLimit: null as number | null,
  tpmLimit: null as number | null,
  dailyReqLimit: null as number | null,
  dailyTokenLimit: null as number | null,
  concurrentLimit: null as number | null,
})

const keyFilters = reactive({
  modelAccessTier: null as ModelAccessTier | null,
  pageNo: 1,
  pageSize: 10,
})

const keysLoading = ref(false)
const keys = ref<ApiKeyResponse[]>([])
const keysTotal = ref(0)

const keyColumns: DataTableColumns<ApiKeyResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '名称', key: 'name' },
  { title: '前缀', key: 'keyPrefix', width: 100 },
  {
    title: '访问层级',
    key: 'modelAccessTier',
    width: 140,
    render: (row) => modelAccessTierLabel(row.modelAccessTier),
  },
  {
    title: '状态',
    key: 'status',
    width: 80,
    render: (row) => h(StatusTag, { status: row.status }),
  },
  {
    title: '操作',
    key: 'actions',
    width: 80,
    render: (row) =>
      h(NButton, { size: 'small', onClick: () => router.push(`/keys/${row.id}`) }, { default: () => '详情' }),
  },
]

const rateLimitPolicyOptions = ref<{ label: string; value: number }[]>([])
const modelAccessPolicyOptions = ref<{ label: string; value: number }[]>([])

async function loadPolicies() {
  const [rateLimits, modelAccess] = await Promise.all([
    listRateLimitPolicies({ tenantId, isEnabled: ENTITY_STATUS.ENABLED, pageNo: 1, pageSize: 100 }),
    listModelAccessPolicies({ tenantId, isEnabled: ENTITY_STATUS.ENABLED, pageNo: 1, pageSize: 100 }),
  ])
  rateLimitPolicies.value = rateLimits.records
  modelAccessPolicies.value = modelAccess.records
  rateLimitPolicyOptions.value = rateLimits.records.map((item) => ({
    label: `#${item.id} ${item.name}`,
    value: item.id,
  }))
  modelAccessPolicyOptions.value = modelAccess.records.map((item) => ({
    label: `#${item.id} ${item.name}`,
    value: item.id,
  }))
}

async function loadKeys() {
  keysLoading.value = true
  try {
    const result = await listApiKeys(tenantId, {
      modelAccessTier: keyFilters.modelAccessTier ?? undefined,
      pageNo: keyFilters.pageNo,
      pageSize: keyFilters.pageSize,
    })
    keys.value = result.records
    keysTotal.value = result.total
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载 Key 列表失败')
  } finally {
    keysLoading.value = false
  }
}

async function loadBalance() {
  balanceLoading.value = true
  try {
    balance.value = await getTenantBalance(tenantId)
    setDebugData({ tenant: tenant.value, balance: balance.value })
  } catch (e) {
    message.error(e instanceof Error ? e.message : '查询余额失败')
  } finally {
    balanceLoading.value = false
  }
}

async function loadAll() {
  loading.value = true
  try {
    tenant.value = await getTenant(tenantId)
    await loadBalance()
    await loadPolicies()
    await loadKeys()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

async function handleTopUp() {
  if (!topUpAmount.value || topUpAmount.value <= 0) {
    message.warning('请输入有效充值金额')
    return
  }
  try {
    balance.value = await topUpTenantBalance(tenantId, { amountUnits: topUpAmount.value })
    setDebugData(balance.value)
    message.success('充值成功')
  } catch (e) {
    message.error(e instanceof Error ? e.message : '充值失败')
  }
}

async function handleCreateKey() {
  if (!keyForm.name.trim()) {
    message.warning('请输入 Key 名称')
    return
  }
  try {
    const result = await createApiKey(tenantId, {
      name: keyForm.name,
      billingScope: keyForm.billingScope,
      userId: keyForm.userId ?? undefined,
      modelAccessTier: keyForm.modelAccessTier,
      rateLimitPolicyId: keyForm.rateLimitPolicyId ?? undefined,
      modelAccessPolicyId: keyForm.modelAccessPolicyId ?? undefined,
      allowedModels: keyForm.allowedModels.trim() || undefined,
      rpmLimit: keyForm.rpmLimit ?? undefined,
      tpmLimit: keyForm.tpmLimit ?? undefined,
      dailyReqLimit: keyForm.dailyReqLimit ?? undefined,
      dailyTokenLimit: keyForm.dailyTokenLimit ?? undefined,
      concurrentLimit: keyForm.concurrentLimit ?? undefined,
    })
    setDebugData(result)
    plaintextKey.value = result.plaintextKey
    showKeyDialog.value = true
    keyForm.name = ''
    await loadKeys()
    message.success('API Key 已创建')
  } catch (e) {
    message.error(e instanceof Error ? e.message : '创建失败')
  }
}

function goToKey() {
  if (!keyLookupId.value) {
    message.warning('请选择 API Key')
    return
  }
  router.push(`/keys/${keyLookupId.value}`)
}

onMounted(loadAll)
</script>

<template>
  <div>
    <PageHeader :title="tenant ? `租户：${tenant.name}` : '租户详情'">
      <template #actions>
        <n-button @click="router.push('/tenants')">返回列表</n-button>
      </template>
    </PageHeader>

    <n-space vertical :size="16">
      <n-card title="基本信息" :loading="loading">
        <n-descriptions v-if="tenant" :column="2" bordered>
          <n-descriptions-item label="ID">{{ tenant.id }}</n-descriptions-item>
          <n-descriptions-item label="编码">{{ tenant.code }}</n-descriptions-item>
          <n-descriptions-item label="名称">{{ tenant.name }}</n-descriptions-item>
          <n-descriptions-item label="状态"><StatusTag :status="tenant.status" /></n-descriptions-item>
          <n-descriptions-item label="邮箱">{{ tenant.contactEmail ?? '-' }}</n-descriptions-item>
          <n-descriptions-item label="负责人">{{ tenant.manager ?? '-' }}</n-descriptions-item>
          <n-descriptions-item label="创建时间">{{ formatDateTime(tenant.createdAt) }}</n-descriptions-item>
        </n-descriptions>
      </n-card>

      <n-card title="租户余额" :loading="balanceLoading">
        <n-space align="center" wrap>
          <n-statistic label="可用余额 (units)" :value="balance?.balanceUnits ?? 0" />
          <n-statistic
            :label="`约合 ${balance?.currency ?? 'CNY'}`"
            :value="formatBalanceCny(balance?.balanceUnits)"
          />
          <n-statistic label="冻结 (units)" :value="balance?.frozenUnits ?? 0" />
          <n-input-number v-model:value="topUpAmount" :min="1" placeholder="充值 units" />
          <n-button type="primary" @click="handleTopUp">充值</n-button>
          <n-button @click="loadBalance">刷新</n-button>
        </n-space>
        <p v-if="balance?.updatedAt" class="hint">
          账本更新时间 {{ formatDateTime(balance.updatedAt) }}；可用余额来自 Redis 实时快照。
        </p>
      </n-card>

      <n-card title="创建 Gateway API Key">
        <n-form :model="keyForm" label-placement="left" label-width="130">
          <n-form-item label="名称" required>
            <n-input v-model:value="keyForm.name" placeholder="key 名称" />
          </n-form-item>
          <n-form-item label="计费范围">
            <n-select v-model:value="keyForm.billingScope" :options="billingScopeOptions" style="width: 160px" />
          </n-form-item>
          <n-form-item v-if="keyForm.billingScope === 'USER'" label="计费用户">
            <UserSelect v-model:value="keyForm.userId" :tenant-id="tenantId" style="width: 280px" />
          </n-form-item>
          <n-form-item label="模型访问层级">
            <n-select
              v-model:value="keyForm.modelAccessTier"
              :options="modelAccessTierOptions"
              style="width: 360px"
            />
          </n-form-item>
          <n-form-item label="限流策略组">
            <n-select
              v-model:value="keyForm.rateLimitPolicyId"
              :options="rateLimitPolicyOptions"
              clearable
              placeholder="可选，绑定后继承策略组限额"
              style="width: 360px"
            />
          </n-form-item>
          <n-form-item label="模型访问策略">
            <n-select
              v-model:value="keyForm.modelAccessPolicyId"
              :options="modelAccessPolicyOptions"
              clearable
              placeholder="可选，绑定后继承策略组模型池"
              style="width: 360px"
            />
          </n-form-item>
          <n-divider title-placement="left">Key 级覆盖（可选，优先级高于策略组）</n-divider>
          <n-form-item label="内联允许模型">
            <n-input
              v-model:value="keyForm.allowedModels"
              placeholder="未绑定模型策略时可填；绑定后作额外覆盖"
            />
          </n-form-item>
          <n-space>
            <n-form-item label="RPM 覆盖">
              <n-input-number v-model:value="keyForm.rpmLimit" :min="1" clearable />
            </n-form-item>
            <n-form-item label="TPM 覆盖">
              <n-input-number v-model:value="keyForm.tpmLimit" :min="1" clearable />
            </n-form-item>
            <n-form-item label="日请求覆盖">
              <n-input-number v-model:value="keyForm.dailyReqLimit" clearable />
            </n-form-item>
            <n-form-item label="日 Token 覆盖">
              <n-input-number v-model:value="keyForm.dailyTokenLimit" clearable />
            </n-form-item>
            <n-form-item label="并发覆盖">
              <n-input-number v-model:value="keyForm.concurrentLimit" :min="0" clearable />
            </n-form-item>
          </n-space>
          <n-form-item>
            <n-button type="primary" @click="handleCreateKey">创建 Key</n-button>
          </n-form-item>
        </n-form>
        <p class="hint">
          未配置策略组时使用内联限流默认值；绑定策略组后，留空的覆盖字段将继承策略组模板。
        </p>
      </n-card>

      <n-card title="租户 API Key 列表">
        <n-space style="margin-bottom: 12px">
          <n-select
            v-model:value="keyFilters.modelAccessTier"
            :options="modelAccessTierOptions"
            placeholder="访问层级筛选"
            clearable
            style="width: 200px"
          />
          <n-button @click="() => { keyFilters.pageNo = 1; loadKeys() }">查询</n-button>
        </n-space>
        <n-data-table
          :loading="keysLoading"
          :columns="keyColumns"
          :data="keys"
          :pagination="{
            page: keyFilters.pageNo,
            pageSize: keyFilters.pageSize,
            itemCount: keysTotal,
            onChange: (p: number) => { keyFilters.pageNo = p; loadKeys() },
          }"
        />
      </n-card>

      <n-card title="按 Key 查询">
        <n-space>
          <ApiKeySelect v-model:value="keyLookupId" :tenant-id="tenantId" style="width: 320px" />
          <n-button @click="goToKey">查看详情 / 策略绑定</n-button>
        </n-space>
      </n-card>
    </n-space>

    <KeyRevealDialog v-model:show="showKeyDialog" :plaintext-key="plaintextKey" title="Gateway API Key（仅展示一次）" />
    <JsonPanel />
  </div>
</template>

<style scoped>
.hint {
  margin: 12px 0 0;
  font-size: 12px;
  color: #888;
}
</style>
