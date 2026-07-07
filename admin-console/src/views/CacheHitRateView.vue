<script setup lang="ts">
import {
  NButton,
  NCard,
  NDataTable,
  NDatePicker,
  NGrid,
  NGridItem,
  NProgress,
  NSelect,
  NSpace,
  NStatistic,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { computed, h, onMounted, reactive, ref, watch } from 'vue'
import { getTenantCacheHitRate } from '@/api/stats'
import JsonPanel from '@/components/JsonPanel.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useAuthStore } from '@/stores/auth'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { CacheHitRateGroupBy } from '@/types/api'
import type { CacheHitRateItemResponse } from '@/types/entities'
import {
  cacheHitRateGroupByDimensionTitle,
  cacheHitRateGroupByOptions,
  formatTokenCount,
} from '@/utils/constants'

const auth = useAuthStore()
const message = useMessage()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<CacheHitRateItemResponse[]>([])

const defaultTenantId = computed(() => (auth.isSuperAdmin ? 1 : auth.tenantId))

const filters = reactive({
  tenantId: defaultTenantId.value as number | null,
  groupBy: 'model' as CacheHitRateGroupBy,
  dateRange: null as [number, number] | null,
})

function initDateRange() {
  const end = new Date()
  end.setHours(0, 0, 0, 0)
  const start = new Date(end)
  start.setDate(start.getDate() - 6)
  filters.dateRange = [start.getTime(), end.getTime()]
}

function toDateParam(ts: number): string {
  const d = new Date(ts)
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

const queryParams = computed(() => {
  const params: {
    start?: string
    end?: string
    group_by: CacheHitRateGroupBy
  } = { group_by: filters.groupBy }
  if (filters.dateRange) {
    params.start = toDateParam(filters.dateRange[0])
    params.end = toDateParam(filters.dateRange[1])
  }
  return params
})

const dimensionTitle = computed(
  () => cacheHitRateGroupByDimensionTitle[filters.groupBy] ?? '维度',
)

const summary = computed(() => {
  let totalPrompt = 0
  let cacheHit = 0
  let cacheMiss = 0
  let cacheWrite = 0
  for (const row of records.value) {
    totalPrompt += row.totalPromptTokens
    cacheHit += row.cacheHitTokens
    cacheMiss += row.cacheMissTokens
    cacheWrite += row.cacheWriteTokens
  }
  const hitPct = totalPrompt > 0 ? (cacheHit * 100) / totalPrompt : 0
  return { totalPrompt, cacheHit, cacheMiss, cacheWrite, hitPct }
})

const columns = computed<DataTableColumns<CacheHitRateItemResponse>>(() => [
  {
    title: dimensionTitle.value,
    key: 'dimensionLabel',
    minWidth: 160,
    render: (row) => row.dimensionLabel || row.dimensionKey,
  },
  {
    title: '命中率',
    key: 'cacheHitPct',
    width: 200,
    render: (row) =>
      h(NProgress, {
        type: 'line',
        percentage: Math.min(100, row.cacheHitPct),
        indicatorPlacement: 'inside',
        processing: false,
        status: row.cacheHitPct >= 50 ? 'success' : row.cacheHitPct >= 20 ? 'warning' : 'error',
      }),
  },
  {
    title: '命中率 %',
    key: 'cacheHitPctValue',
    width: 100,
    align: 'right',
    render: (row) => `${row.cacheHitPct.toFixed(1)}%`,
  },
  {
    title: 'Prompt Token',
    key: 'totalPromptTokens',
    width: 120,
    align: 'right',
    render: (row) => formatTokenCount(row.totalPromptTokens),
  },
  {
    title: 'Cache Hit',
    key: 'cacheHitTokens',
    width: 110,
    align: 'right',
    render: (row) => formatTokenCount(row.cacheHitTokens),
  },
  {
    title: 'Cache Miss',
    key: 'cacheMissTokens',
    width: 110,
    align: 'right',
    render: (row) => formatTokenCount(row.cacheMissTokens),
  },
  {
    title: 'Cache Write',
    key: 'cacheWriteTokens',
    width: 110,
    align: 'right',
    render: (row) => formatTokenCount(row.cacheWriteTokens),
  },
])

async function loadData() {
  if (filters.tenantId == null) {
    message.warning('请选择租户')
    return
  }
  loading.value = true
  try {
    const result = await getTenantCacheHitRate(filters.tenantId, queryParams.value)
    records.value = result
    setDebugData(result)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

watch(
  () => filters.tenantId,
  (tenantId) => {
    if (tenantId != null) {
      loadData()
    }
  },
)

onMounted(() => {
  initDateRange()
  if (filters.tenantId != null) {
    loadData()
  }
})
</script>

<template>
  <div>
    <PageHeader
      title="缓存命中率"
      subtitle="hit / (hit + miss + write) × 100%，数据来自 billing_ledger 分档 Prompt Token"
    />

    <n-space vertical :size="16">
      <n-space align="center" wrap>
        <TenantSelect
          v-if="auth.isSuperAdmin"
          v-model:value="filters.tenantId"
          :clearable="false"
          placeholder="选择租户"
          style="width: 220px"
        />
        <n-date-picker
          v-model:value="filters.dateRange"
          type="daterange"
          clearable
          style="width: 280px"
        />
        <n-select
          v-model:value="filters.groupBy"
          :options="cacheHitRateGroupByOptions"
          style="width: 140px"
        />
        <n-button type="primary" :loading="loading" @click="loadData">查询</n-button>
      </n-space>

      <n-grid :cols="4" :x-gap="16">
        <n-grid-item>
          <n-card size="small">
            <n-statistic label="整体命中率" :value="`${summary.hitPct.toFixed(1)}%`" />
          </n-card>
        </n-grid-item>
        <n-grid-item>
          <n-card size="small">
            <n-statistic label="Prompt Token 合计" :value="formatTokenCount(summary.totalPrompt)" />
          </n-card>
        </n-grid-item>
        <n-grid-item>
          <n-card size="small">
            <n-statistic label="Cache Hit 合计" :value="formatTokenCount(summary.cacheHit)" />
          </n-card>
        </n-grid-item>
        <n-grid-item>
          <n-card size="small">
            <n-statistic label="Cache Miss 合计" :value="formatTokenCount(summary.cacheMiss)" />
          </n-card>
        </n-grid-item>
      </n-grid>

      <n-data-table
        :loading="loading"
        :columns="columns"
        :data="records"
        :pagination="false"
        :bordered="false"
        size="small"
      />

      <p v-if="!loading && records.length === 0" class="empty-hint">
        所选时间范围内暂无带 Prompt 分档 Token 的 billing_ledger 数据。
      </p>
    </n-space>

    <JsonPanel />
  </div>
</template>

<style scoped>
.empty-hint {
  margin: 0;
  font-size: 13px;
  color: #888;
}
</style>
