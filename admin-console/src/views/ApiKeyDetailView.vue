<script setup lang="ts">
import {
  NButton,
  NCard,
  NDescriptions,
  NDescriptionsItem,
  NForm,
  NFormItem,
  NInputNumber,
  NSpace,
  useDialog,
  useMessage,
} from 'naive-ui'
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { disableApiKey, getApiKey, getApiKeyRateLimit, updateApiKeyRateLimit } from '@/api/apiKeys'
import JsonPanel from '@/components/JsonPanel.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { ApiKeyRateLimitResponse, ApiKeyResponse } from '@/types/entities'
import { formatDateTime } from '@/utils/constants'

const route = useRoute()
const router = useRouter()
const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const keyId = Number(route.params.id)
const apiKey = ref<ApiKeyResponse | null>(null)
const rateLimit = ref<ApiKeyRateLimitResponse | null>(null)
const loading = ref(false)

const rateForm = reactive({
  rpmLimit: 60,
  tpmLimit: 100000,
  dailyReqLimit: 10000,
  dailyTokenLimit: 1000000,
  concurrentLimit: 10,
  status: 1,
})

async function loadAll() {
  loading.value = true
  try {
    apiKey.value = await getApiKey(keyId)
    rateLimit.value = await getApiKeyRateLimit(keyId)
    Object.assign(rateForm, {
      rpmLimit: rateLimit.value.rpmLimit,
      tpmLimit: rateLimit.value.tpmLimit,
      dailyReqLimit: rateLimit.value.dailyReqLimit,
      dailyTokenLimit: rateLimit.value.dailyTokenLimit,
      concurrentLimit: rateLimit.value.concurrentLimit,
      status: rateLimit.value.status,
    })
    setDebugData({ apiKey: apiKey.value, rateLimit: rateLimit.value })
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

async function saveRateLimit() {
  try {
    rateLimit.value = await updateApiKeyRateLimit(keyId, { ...rateForm })
    setDebugData(rateLimit.value)
    message.success('限流策略已更新')
  } catch (e) {
    message.error(e instanceof Error ? e.message : '更新失败')
  }
}

function confirmDisable() {
  dialog.warning({
    title: '确认禁用',
    content: '禁用后该 Gateway Key 将无法调用 API。',
    positiveText: '禁用',
    negativeText: '取消',
    onPositiveClick: async () => {
      await disableApiKey(keyId)
      message.success('已禁用')
      await loadAll()
    },
  })
}

onMounted(loadAll)
</script>

<template>
  <div>
    <PageHeader :title="apiKey ? `API Key: ${apiKey.name}` : 'API Key 详情'">
      <template #actions>
        <n-button @click="router.back()">返回</n-button>
        <n-button type="error" @click="confirmDisable">禁用 Key</n-button>
      </template>
    </PageHeader>

    <n-space vertical :size="16">
      <n-card title="Key 信息" :loading="loading">
        <n-descriptions v-if="apiKey" :column="2" bordered>
          <n-descriptions-item label="ID">{{ apiKey.id }}</n-descriptions-item>
          <n-descriptions-item label="名称">{{ apiKey.name }}</n-descriptions-item>
          <n-descriptions-item label="前缀">{{ apiKey.keyPrefix }}</n-descriptions-item>
          <n-descriptions-item label="租户 ID">{{ apiKey.tenantId }}</n-descriptions-item>
          <n-descriptions-item label="计费范围">{{ apiKey.billingScope }}</n-descriptions-item>
          <n-descriptions-item label="用户 ID">{{ apiKey.userId ?? '-' }}</n-descriptions-item>
          <n-descriptions-item label="状态"><StatusTag :status="apiKey.status" /></n-descriptions-item>
          <n-descriptions-item label="创建时间">{{ formatDateTime(apiKey.createdAt) }}</n-descriptions-item>
        </n-descriptions>
      </n-card>

      <n-card title="限流策略">
        <n-form :model="rateForm" label-placement="left" label-width="140">
          <n-form-item label="RPM"><n-input-number v-model:value="rateForm.rpmLimit" :min="1" /></n-form-item>
          <n-form-item label="TPM"><n-input-number v-model:value="rateForm.tpmLimit" :min="1" /></n-form-item>
          <n-form-item label="日请求上限"><n-input-number v-model:value="rateForm.dailyReqLimit" :min="0" /></n-form-item>
          <n-form-item label="日 Token 上限"><n-input-number v-model:value="rateForm.dailyTokenLimit" :min="0" /></n-form-item>
          <n-form-item label="并发上限"><n-input-number v-model:value="rateForm.concurrentLimit" :min="0" /></n-form-item>
          <n-form-item label="状态码"><n-input-number v-model:value="rateForm.status" :min="1" /></n-form-item>
          <n-form-item>
            <n-button type="primary" @click="saveRateLimit">保存限流</n-button>
          </n-form-item>
        </n-form>
      </n-card>
    </n-space>

    <JsonPanel />
  </div>
</template>
