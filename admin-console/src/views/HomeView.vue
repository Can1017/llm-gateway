<script setup lang="ts">
import { NButton, NCard, NGrid, NGridItem, NSpace, NStatistic } from 'naive-ui'
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { getBillingSummary } from '@/api/billing'
import { useAuthStore } from '@/stores/auth'
import JsonPanel from '@/components/JsonPanel.vue'
import { formatTokenCount } from '@/utils/constants'

const auth = useAuthStore()
const router = useRouter()

const summaryLoading = ref(false)
const totalCostCny = ref<number | null>(null)
const totalTokens = ref<number | null>(null)
const totalRequests = ref<number | null>(null)
const activeKeys = ref<number | null>(null)

const defaultTenantId = computed(() => (auth.isSuperAdmin ? 1 : auth.tenantId))

function formatCny(value: number | null | undefined): string {
  if (value == null || Number.isNaN(value)) return '-'
  return `¥${value.toFixed(2)}`
}

function toDateParam(d: Date): string {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

async function loadSummary() {
  if (!auth.hasRole(['SUPER_ADMIN', 'TENANT_ADMIN']) || defaultTenantId.value == null) {
    return
  }
  summaryLoading.value = true
  try {
    const end = new Date()
    end.setHours(0, 0, 0, 0)
    const start = new Date(end)
    start.setDate(start.getDate() - 6)
    const data = await getBillingSummary({
      tenant_id: defaultTenantId.value,
      start: toDateParam(start),
      end: toDateParam(end),
    })
    totalCostCny.value = data.totalCostCny
    totalTokens.value = data.totalTokens
    totalRequests.value = data.totalRequests
    activeKeys.value = data.activeKeys
  } catch {
    totalCostCny.value = null
  } finally {
    summaryLoading.value = false
  }
}

onMounted(loadSummary)
</script>

<template>
  <div>
    <n-grid :cols="3" :x-gap="16">
      <n-grid-item>
        <n-card title="当前用户">
          <n-statistic label="用户名" :value="auth.user?.username ?? '-'" />
        </n-card>
      </n-grid-item>
      <n-grid-item>
        <n-card title="角色">
          <n-statistic label="Admin Role" :value="auth.user?.role ?? '-'" />
        </n-card>
      </n-grid-item>
      <n-grid-item>
        <n-card title="租户范围">
          <n-statistic
            label="tenantId"
            :value="auth.user?.tenantId != null ? String(auth.user.tenantId) : '全局'"
          />
        </n-card>
      </n-grid-item>
    </n-grid>

    <div v-if="auth.hasRole(['SUPER_ADMIN', 'TENANT_ADMIN'])" style="margin-top: 16px">
      <n-card title="近 7 日计费概览" :loading="summaryLoading">
        <n-grid :cols="4" :x-gap="16">
          <n-grid-item>
            <n-statistic label="总费用" :value="formatCny(totalCostCny)" />
          </n-grid-item>
          <n-grid-item>
            <n-statistic label="总 Tokens" :value="formatTokenCount(totalTokens)" />
          </n-grid-item>
          <n-grid-item>
            <n-statistic label="总请求" :value="totalRequests != null ? String(totalRequests) : '-'" />
          </n-grid-item>
          <n-grid-item>
            <n-statistic label="活跃 Key" :value="activeKeys != null ? String(activeKeys) : '-'" />
          </n-grid-item>
        </n-grid>
        <div style="margin-top: 12px">
          <n-button type="primary" @click="router.push('/billing-summary')">查看计费大盘</n-button>
        </div>
      </n-card>
    </div>

    <div style="margin-top: 16px">
      <n-card title="可观测性">
        <p>查看租户 Token 消耗、费用、Prompt 缓存命中率与 Gateway 请求审计日志。</p>
        <n-space v-if="auth.hasRole(['SUPER_ADMIN', 'TENANT_ADMIN'])">
          <n-button type="primary" @click="router.push('/billing-summary')">计费大盘</n-button>
          <n-button @click="router.push('/usage-stats')">用量统计</n-button>
          <n-button @click="router.push('/cache-hit-rate')">缓存命中率</n-button>
          <n-button @click="router.push('/request-logs')">请求日志</n-button>
        </n-space>
      </n-card>
    </div>
    <div style="margin-top: 16px">
      <n-card title="说明">
        <p>这是 ArkGateway 内部开发调试控制台，用于调用 Admin REST API 并观察响应。</p>
        <p>Gateway 推理测试请使用仓库 <code>scripts/</code> 下的 curl 脚本，不在此控制台范围内。</p>
      </n-card>
    </div>
    <div style="margin-top: 16px">
      <JsonPanel />
    </div>
  </div>
</template>

<style scoped>
p {
  margin: 0 0 8px;
  line-height: 1.6;
}
</style>
