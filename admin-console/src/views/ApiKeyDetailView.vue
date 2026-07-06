<script setup lang="ts">
import {
  NButton,
  NCard,
  NDescriptions,
  NDescriptionsItem,
  NForm,
  NFormItem,
  NInputNumber,
  NSelect,
  NSpace,
  useDialog,
  useMessage,
} from 'naive-ui'
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { disableApiKey, getApiKey, getApiKeyRateLimit, updateApiKey, updateApiKeyRateLimit } from '@/api/apiKeys'
import { getModelAccessPolicy } from '@/api/modelAccessPolicies'
import { getRateLimitPolicy } from '@/api/rateLimitPolicies'
import JsonPanel from '@/components/JsonPanel.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { ApiKeyRateLimitResponse, ApiKeyResponse } from '@/types/entities'
import type { ModelAccessTier } from '@/types/api'
import { formatDateTime, modelAccessTierLabel, modelAccessTierOptions } from '@/utils/constants'

const tierForm = reactive({
  modelAccessTier: 'CAPABILITY_ONLY' as ModelAccessTier,
})

const route = useRoute()
const router = useRouter()
const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const keyId = Number(route.params.id)
const apiKey = ref<ApiKeyResponse | null>(null)
const rateLimit = ref<ApiKeyRateLimitResponse | null>(null)
const rateLimitPolicyName = ref<string | null>(null)
const modelAccessPolicyName = ref<string | null>(null)
const loading = ref(false)

const rateForm = reactive({
  rpmLimit: null as number | null,
  tpmLimit: null as number | null,
  dailyReqLimit: null as number | null,
  dailyTokenLimit: null as number | null,
  concurrentLimit: null as number | null,
  status: 1,
})

async function loadAll() {
  loading.value = true
  rateLimitPolicyName.value = null
  modelAccessPolicyName.value = null
  try {
    apiKey.value = await getApiKey(keyId)
    rateLimit.value = await getApiKeyRateLimit(keyId)

    if (apiKey.value.rateLimitPolicyId) {
      const policy = await getRateLimitPolicy(apiKey.value.rateLimitPolicyId)
      rateLimitPolicyName.value = policy.name
    }
    if (apiKey.value.modelAccessPolicyId) {
      const policy = await getModelAccessPolicy(apiKey.value.modelAccessPolicyId)
      modelAccessPolicyName.value = policy.name
    }

    Object.assign(rateForm, {
      rpmLimit: rateLimit.value.rpmLimit,
      tpmLimit: rateLimit.value.tpmLimit,
      dailyReqLimit: rateLimit.value.dailyReqLimit,
      dailyTokenLimit: rateLimit.value.dailyTokenLimit,
      concurrentLimit: rateLimit.value.concurrentLimit,
      status: rateLimit.value.status,
    })
    tierForm.modelAccessTier = apiKey.value.modelAccessTier
    setDebugData({ apiKey: apiKey.value, rateLimit: rateLimit.value })
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

async function saveTier() {
  try {
    apiKey.value = await updateApiKey(keyId, { modelAccessTier: tierForm.modelAccessTier })
    setDebugData(apiKey.value)
    message.success('模型访问层级已更新')
  } catch (e) {
    message.error(e instanceof Error ? e.message : '更新失败')
  }
}

async function saveRateLimit() {
  if (
    rateForm.rpmLimit == null ||
    rateForm.tpmLimit == null ||
    rateForm.dailyReqLimit == null ||
    rateForm.dailyTokenLimit == null ||
    rateForm.concurrentLimit == null
  ) {
    message.warning('绑定策略组时，内联限流字段留空表示继承；保存前请填写完整数值或先在创建时指定覆盖值')
    return
  }
  try {
    rateLimit.value = await updateApiKeyRateLimit(keyId, {
      rpmLimit: rateForm.rpmLimit,
      tpmLimit: rateForm.tpmLimit,
      dailyReqLimit: rateForm.dailyReqLimit,
      dailyTokenLimit: rateForm.dailyTokenLimit,
      concurrentLimit: rateForm.concurrentLimit,
      status: rateForm.status,
    })
    setDebugData(rateLimit.value)
    message.success('内联限流已更新')
    await loadAll()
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
          <n-descriptions-item label="限流策略组">
            <template v-if="apiKey.rateLimitPolicyId">
              <n-button
                text
                type="primary"
                @click="router.push('/rate-limit-policies')"
              >
                #{{ apiKey.rateLimitPolicyId }} {{ rateLimitPolicyName ?? '...' }}
              </n-button>
            </template>
            <template v-else>-</template>
          </n-descriptions-item>
          <n-descriptions-item label="模型访问策略">
            <template v-if="apiKey.modelAccessPolicyId">
              <n-button
                text
                type="primary"
                @click="router.push('/model-access-policies')"
              >
                #{{ apiKey.modelAccessPolicyId }} {{ modelAccessPolicyName ?? '...' }}
              </n-button>
            </template>
            <template v-else>-</template>
          </n-descriptions-item>
          <n-descriptions-item label="内联允许模型">{{ apiKey.allowedModels ?? '-' }}</n-descriptions-item>
          <n-descriptions-item label="模型访问层级">{{ modelAccessTierLabel(apiKey.modelAccessTier) }}</n-descriptions-item>
          <n-descriptions-item label="状态"><StatusTag :status="apiKey.status" /></n-descriptions-item>
          <n-descriptions-item label="创建时间">{{ formatDateTime(apiKey.createdAt) }}</n-descriptions-item>
        </n-descriptions>
      </n-card>

      <n-card title="模型访问层级">
        <n-form :model="tierForm" label-placement="left" label-width="140">
          <n-form-item label="访问层级">
            <n-select v-model:value="tierForm.modelAccessTier" :options="modelAccessTierOptions" style="width: 280px" />
          </n-form-item>
          <n-form-item>
            <n-button type="primary" @click="saveTier">保存访问层级</n-button>
          </n-form-item>
        </n-form>
        <p class="hint">
          CAPABILITY_ONLY：仅可调用能力模型（如 text-budget）；NAMED_AND_CAPABILITY：可同时调用命名模型与能力模型。
        </p>
      </n-card>

      <n-card title="内联限流（Key 级覆盖）">
        <p v-if="apiKey?.rateLimitPolicyId" class="hint">
          已绑定限流策略组 #{{ apiKey.rateLimitPolicyId }}；此处 NULL/空值字段在 Gateway 侧继承策略组。
        </p>
        <n-form :model="rateForm" label-placement="left" label-width="140">
          <n-form-item label="RPM">
            <n-input-number v-model:value="rateForm.rpmLimit" :min="1" clearable />
          </n-form-item>
          <n-form-item label="TPM">
            <n-input-number v-model:value="rateForm.tpmLimit" :min="1" clearable />
          </n-form-item>
          <n-form-item label="日请求上限">
            <n-input-number v-model:value="rateForm.dailyReqLimit" clearable />
          </n-form-item>
          <n-form-item label="日 Token 上限">
            <n-input-number v-model:value="rateForm.dailyTokenLimit" clearable />
          </n-form-item>
          <n-form-item label="并发上限">
            <n-input-number v-model:value="rateForm.concurrentLimit" :min="0" clearable />
          </n-form-item>
          <n-form-item label="状态码">
            <n-input-number v-model:value="rateForm.status" :min="1" />
          </n-form-item>
          <n-form-item>
            <n-button type="primary" @click="saveRateLimit">保存内联限流</n-button>
          </n-form-item>
        </n-form>
      </n-card>
    </n-space>

    <JsonPanel />
  </div>
</template>

<style scoped>
.hint {
  margin: 0 0 12px;
  font-size: 12px;
  color: #888;
}
</style>
