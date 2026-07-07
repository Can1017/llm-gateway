<script setup lang="ts">
import {
  NButton,
  NCard,
  NDataTable,
  NDatePicker,
  NForm,
  NFormItem,
  NGrid,
  NGridItem,
  NProgress,
  NStatistic,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { computed, h, onMounted, reactive, ref } from 'vue'
import { getBillingSummary, type BillingSummaryDailyTrendItem, type BillingSummaryModelItem, type BillingSummaryUserItem } from '@/api/billing'
import JsonPanel from '@/components/JsonPanel.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useAuthStore } from '@/stores/auth'
import { useDebugPanel } from '@/composables/useDebugPanel'
import { formatTokenCount } from '@/utils/constants'

const auth = useAuthStore()
const message = useMessage()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const summary = ref<Awaited<ReturnType<typeof getBillingSummary>> | null>(null)

const defaultTenantId = computed(() => (auth.isSuperAdmin ? 1 : auth.tenantId))

const filters = reactive({
  tenantId: defaultTenantId.value as number | null,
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

function formatCny(value: number | null | undefined): string {
  if (value == null || Number.isNaN(value)) return '-'
  return `¥${value.toFixed(2)}`
}

const topModelColumns: DataTableColumns<BillingSummaryModelItem> = [
  { title: '模型', key: 'modelName', minWidth: 160 },
  {
    title: '费用 (CNY)',
    key: 'costCny',
    width: 120,
    render: (row) => formatCny(row.costCny),
  },
  {
    title: '占比',
    key: 'sharePct',
    width: 180,
    render: (row) =>
      hProgress(row.sharePct, `${row.sharePct.toFixed(1)}%`),
  },
]

const topUserColumns: DataTableColumns<BillingSummaryUserItem> = [
  { title: '用户 ID', key: 'userId', width: 90, render: (row) => row.userId ?? '-' },
  { title: '显示名', key: 'displayName', minWidth: 140 },
  {
    title: '费用 (CNY)',
    key: 'costCny',
    width: 120,
    render: (row) => formatCny(row.costCny),
  },
  {
    title: '占比',
    key: 'sharePct',
    width: 180,
    render: (row) =>
      hProgress(row.sharePct, `${row.sharePct.toFixed(1)}%`),
  },
]

const trendColumns: DataTableColumns<BillingSummaryDailyTrendItem> = [
  { title: '日期', key: 'date', width: 120 },
  {
    title: '费用 (CNY)',
    key: 'costCny',
    width: 120,
    render: (row) => formatCny(row.costCny),
  },
  {
    title: 'Tokens',
    key: 'tokens',
    width: 120,
    render: (row) => formatTokenCount(row.tokens),
  },
]

function hProgress(pct: number, label: string) {
  return h(
    'div',
    { style: 'display:flex;align-items:center;gap:8px' },
    [
      h(NProgress, {
        type: 'line',
        percentage: Math.min(100, Math.max(0, pct)),
        showIndicator: false,
        style: 'flex:1',
      }),
      h('span', { style: 'min-width:48px;text-align:right' }, label),
    ],
  )
}

async function loadData() {
  if (filters.tenantId == null) {
    message.warning('请选择租户')
    return
  }
  loading.value = true
  try {
    const params: Parameters<typeof getBillingSummary>[0] = {
      tenant_id: filters.tenantId,
    }
    if (filters.dateRange) {
      params.start = toDateParam(filters.dateRange[0])
      params.end = toDateParam(filters.dateRange[1])
    }
    summary.value = await getBillingSummary(params)
    setDebugData(summary.value)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  initDateRange()
  loadData()
})
</script>

<template>
  <div>
    <PageHeader title="计费大盘" subtitle="租户费用、用量与 Top 模型/用户（数据来自 billing_ledger）" />

    <n-form inline label-placement="left" style="margin-bottom: 16px">
      <n-form-item v-if="auth.isSuperAdmin" label="租户">
        <TenantSelect v-model:value="filters.tenantId" style="width: 200px" />
      </n-form-item>
      <n-form-item label="日期范围">
        <n-date-picker v-model:value="filters.dateRange" type="daterange" clearable />
      </n-form-item>
      <n-form-item>
        <n-button type="primary" :loading="loading" @click="loadData">查询</n-button>
      </n-form-item>
    </n-form>

    <n-grid v-if="summary" :cols="4" :x-gap="16" :y-gap="16">
      <n-grid-item>
        <n-card>
          <n-statistic label="总费用 (CNY)" :value="formatCny(summary.totalCostCny)" />
        </n-card>
      </n-grid-item>
      <n-grid-item>
        <n-card>
          <n-statistic label="总 Tokens" :value="formatTokenCount(summary.totalTokens)" />
        </n-card>
      </n-grid-item>
      <n-grid-item>
        <n-card>
          <n-statistic label="总请求数" :value="String(summary.totalRequests)" />
        </n-card>
      </n-grid-item>
      <n-grid-item>
        <n-card>
          <n-statistic label="活跃 API Key" :value="String(summary.activeKeys)" />
        </n-card>
      </n-grid-item>
    </n-grid>

    <n-grid v-if="summary" :cols="2" :x-gap="16" style="margin-top: 16px">
      <n-grid-item>
        <n-card title="Top 模型（按费用）" size="small">
          <n-data-table
            :columns="topModelColumns"
            :data="summary.topModels"
            :bordered="false"
            size="small"
            :pagination="false"
          />
        </n-card>
      </n-grid-item>
      <n-grid-item>
        <n-card title="Top 用户（按费用）" size="small">
          <n-data-table
            :columns="topUserColumns"
            :data="summary.topUsers"
            :bordered="false"
            size="small"
            :pagination="false"
          />
        </n-card>
      </n-grid-item>
    </n-grid>

    <n-card v-if="summary" title="每日费用趋势" size="small" style="margin-top: 16px">
      <n-data-table
        :columns="trendColumns"
        :data="summary.dailyCostTrend"
        :bordered="false"
        size="small"
        :pagination="false"
      />
    </n-card>

    <JsonPanel />
  </div>
</template>
