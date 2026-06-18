<script setup lang="ts">
import {
  NButton,
  NCard,
  NDescriptions,
  NDescriptionsItem,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NSelect,
  NSpace,
  NStatistic,
  useMessage,
} from 'naive-ui'
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { createApiKey } from '@/api/apiKeys'
import { getTenant, getTenantBalance, topUpTenantBalance } from '@/api/tenants'
import JsonPanel from '@/components/JsonPanel.vue'
import KeyRevealDialog from '@/components/KeyRevealDialog.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { BalanceResponse, TenantResponse } from '@/types/entities'
import { billingScopeOptions, formatDateTime } from '@/utils/constants'

const route = useRoute()
const router = useRouter()
const message = useMessage()
const { setDebugData } = useDebugPanel()

const tenantId = Number(route.params.id)
const tenant = ref<TenantResponse | null>(null)
const balance = ref<BalanceResponse | null>(null)
const loading = ref(false)

const topUpAmount = ref<number | null>(1000)
const keyLookupId = ref('')
const showKeyDialog = ref(false)
const plaintextKey = ref('')

const keyForm = reactive({
  name: '',
  billingScope: 'TENANT' as 'TENANT' | 'USER',
  userId: null as number | null,
})

async function loadAll() {
  loading.value = true
  try {
    tenant.value = await getTenant(tenantId)
    balance.value = await getTenantBalance(tenantId)
    setDebugData({ tenant: tenant.value, balance: balance.value })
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
    })
    setDebugData(result)
    plaintextKey.value = result.plaintextKey
    showKeyDialog.value = true
    keyForm.name = ''
    message.success('API Key 已创建')
  } catch (e) {
    message.error(e instanceof Error ? e.message : '创建失败')
  }
}

function goToKey() {
  const id = Number(keyLookupId.value)
  if (!id) {
    message.warning('请输入 Key ID')
    return
  }
  router.push(`/keys/${id}`)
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

      <n-card title="租户余额">
        <n-space align="center">
          <n-statistic label="可用余额 (units)" :value="balance?.balanceUnits ?? 0" />
          <n-statistic label="冻结" :value="balance?.frozenUnits ?? 0" />
          <n-input-number v-model:value="topUpAmount" :min="1" placeholder="充值金额" />
          <n-button type="primary" @click="handleTopUp">充值</n-button>
        </n-space>
      </n-card>

      <n-card title="创建 Gateway API Key">
        <n-form inline :model="keyForm">
          <n-form-item label="名称">
            <n-input v-model:value="keyForm.name" placeholder="key 名称" />
          </n-form-item>
          <n-form-item label="计费范围">
            <n-select v-model:value="keyForm.billingScope" :options="billingScopeOptions" style="width: 120px" />
          </n-form-item>
          <n-form-item v-if="keyForm.billingScope === 'USER'" label="用户 ID">
            <n-input-number v-model:value="keyForm.userId" :min="1" />
          </n-form-item>
          <n-form-item>
            <n-button type="primary" @click="handleCreateKey">创建 Key</n-button>
          </n-form-item>
        </n-form>
      </n-card>

      <n-card title="按 ID 查询 API Key">
        <n-space>
          <n-input v-model:value="keyLookupId" placeholder="Key ID" style="width: 160px" />
          <n-button @click="goToKey">查看详情 / 限流</n-button>
        </n-space>
        <p class="hint">后端暂无按租户列出 Key 的接口，创建后请记录 ID 或通过此处查询。</p>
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
