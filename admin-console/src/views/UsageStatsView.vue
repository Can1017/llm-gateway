<script setup lang="ts">
import {
  NButton,
  NCard,
  NDataTable,
  NDatePicker,
  NGrid,
  NGridItem,
  NSelect,
  NSpace,
  NStatistic,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { getTenantUsage } from '@/api/stats'
import JsonPanel from '@/components/JsonPanel.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useAuthStore } from '@/stores/auth'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { UsageGroupBy } from '@/types/api'
import type { UsageStatsItemResponse } from '@/types/entities'
import {
  formatBalanceCny,
  formatTokenCount,
  usageGroupByDimensionTitle,
  usageGroupByOptions,
} from '@/utils/constants'

const auth = useAuthStore()
const message = useMessage()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<UsageStatsItemResponse[]>([])

const defaultTenantId = computed(() => (auth.isSuperAdmin ? 1 : auth.tenantId))

const filters = reactive({
  tenantId: defaultTenantId.value as number | null,
  groupBy: 'date' as UsageGroupBy,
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
    group_by: UsageGroupBy
  } = { group_by: filters.groupBy }
  if (filters.dateRange) {
    params.start = toDateParam(filters.dateRange[0])
    params.end = toDateParam(filters.dateRange[1])
  }
  return params
})

const dimensionTitle = computed(
  () => usageGroupByDimensionTitle[filters.groupBy] ?? '维度',
)

const summary = computed(() => {
  let totalTokens = 0
  let costUnits = 0
  let requests = 0
  for (const row of records.value) {
    totalTokens += row.totalTokens
    costUnits += row.costUnits
    requests += row.requests
  }
  return { totalTokens, costUnits, requests }
})

const columns = computed<DataTableColumns<UsageStatsItemResponse>>(() => [
  {
    title: dimensionTitle.value,
    key: 'dimensionLabel',
    minWidth: 160,
    render: (row) => row.dimensionLabel || row.dimensionKey,
  },
  {
    title: 'Token 总量',
    key: 'totalTokens',
    width: 120,
    align: 'right',
    render: (row) => formatTokenCount(row.totalTokens),
  },
  {
    title: '费用 (CNY)',
    key: 'costCny',
    width: 120,
    align: 'right',
    render: (row) => row.costCny.toFixed(2),
  },
  {
    title: '请求数',
    key: 'requests',
    width: 100,
    align: 'right',
  },
  {
    title: 'Units',
    key: 'costUnits',
    width: 120,
    align: 'right',
    render: (row) => row.costUnits.toLocaleString('zh-CN'),
  },
])

async function loadData() {
  if (filters.tenantId == null) {
    message.warning('请选择租户')
    return
  }
  loading.value = true
  try {
    const result = await getTenantUsage(filters.tenantId, queryParams.value)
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
    <PageHeader title="用量统计" subtitle="基于 billing_ledger 聚合，数据源为 Billing Engine 小时级扣费流水" />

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
          :options="usageGroupByOptions"
          style="width: 160px"
        />
        <n-button type="primary" :loading="loading" @click="loadData">查询</n-button>
      </n-space>

      <n-grid :cols="3" :x-gap="16">
        <n-grid-item>
          <n-card size="small">
            <n-statistic label="Token 合计" :value="formatTokenCount(summary.totalTokens)" />
          </n-card>
        </n-grid-item>
        <n-grid-item>
          <n-card size="small">
            <n-statistic
              label="费用合计 (CNY)"
              :value="formatBalanceCny(summary.costUnits)"
            />
          </n-card>
        </n-grid-item>
        <n-grid-item>
          <n-card size="small">
            <n-statistic label="请求合计" :value="summary.requests" />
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
        所选时间范围内暂无 billing_ledger 数据。请确认 Billing Engine 已消费 Kafka 并完成 flush。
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
