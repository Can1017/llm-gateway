<script setup lang="ts">
import {
  NButton,
  NDataTable,
  NDatePicker,
  NDescriptions,
  NDescriptionsItem,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NSpace,
  NTag,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { computed, h, onMounted, reactive, ref, watch } from 'vue'
import { getRequestLog, listRequestLogs } from '@/api/requestLogs'
import JsonPanel from '@/components/JsonPanel.vue'
import ApiKeySelect from '@/components/lookup/ApiKeySelect.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useAuthStore } from '@/stores/auth'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { RequestLogResponse } from '@/types/entities'
import { formatDateTime, formatTokenCount } from '@/utils/constants'

const auth = useAuthStore()
const message = useMessage()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const detailLoading = ref(false)
const records = ref<RequestLogResponse[]>([])
const total = ref(0)
const showDetail = ref(false)
const detail = ref<RequestLogResponse | null>(null)

const defaultTenantId = computed(() => (auth.isSuperAdmin ? 1 : auth.tenantId))

const filters = reactive({
  tenantId: defaultTenantId.value as number | null,
  apiKeyId: null as number | null,
  model: '',
  status: null as number | null,
  dateRange: null as [number, number] | null,
  page: 1,
  pageSize: 20,
})

function initDateRange() {
  const end = new Date()
  const start = new Date(end)
  start.setDate(start.getDate() - 7)
  filters.dateRange = [start.getTime(), end.getTime()]
}

function toDateTimeParam(ts: number): string {
  const d = new Date(ts)
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  const h = String(d.getHours()).padStart(2, '0')
  const min = String(d.getMinutes()).padStart(2, '0')
  const sec = String(d.getSeconds()).padStart(2, '0')
  return `${y}-${m}-${day}T${h}:${min}:${sec}`
}

const apiKeyTenantId = computed(() => filters.tenantId ?? auth.tenantId ?? 0)

const columns: DataTableColumns<RequestLogResponse> = [
  {
    title: 'Trace ID',
    key: 'traceId',
    minWidth: 280,
    ellipsis: { tooltip: true },
    render: (row) =>
      h(
        NButton,
        { text: true, type: 'primary', onClick: () => openDetail(row.traceId) },
        { default: () => row.traceId },
      ),
  },
  { title: '模型', key: 'modelName', width: 140, ellipsis: { tooltip: true } },
  {
    title: 'Key 前缀',
    key: 'apiKeyPrefix',
    width: 120,
    render: (row) => row.apiKeyPrefix ?? '-',
  },
  {
    title: '渠道',
    key: 'channelName',
    width: 120,
    render: (row) => row.channelName ?? (row.channelId != null ? `#${row.channelId}` : '-'),
  },
  {
    title: 'HTTP',
    key: 'httpStatus',
    width: 70,
    render: (row) => {
      if (row.httpStatus == null) return '-'
      const type = row.httpStatus >= 200 && row.httpStatus < 300 ? 'success' : 'error'
      return h(NTag, { size: 'small', type }, { default: () => String(row.httpStatus) })
    },
  },
  {
    title: 'Tokens',
    key: 'tokens.total',
    width: 90,
    render: (row) => formatTokenCount(row.tokens.total),
  },
  {
    title: 'TTFB (ms)',
    key: 'ttfbMs',
    width: 90,
    render: (row) => (row.ttfbMs != null ? String(row.ttfbMs) : '-'),
  },
  {
    title: '耗时 (ms)',
    key: 'durationMs',
    width: 90,
    render: (row) => (row.durationMs != null ? String(row.durationMs) : '-'),
  },
  {
    title: '流式',
    key: 'streaming',
    width: 70,
    render: (row) =>
      h(NTag, { size: 'small', type: row.streaming ? 'info' : 'default' }, {
        default: () => (row.streaming ? '是' : '否'),
      }),
  },
  {
    title: 'Failover',
    key: 'failover',
    width: 90,
    render: (row) =>
      row.failover
        ? h(NTag, { size: 'small', type: 'warning' }, { default: () => '是' })
        : '-',
  },
  {
    title: '时间',
    key: 'createdAt',
    width: 170,
    render: (row) => formatDateTime(row.createdAt),
  },
]

async function loadData() {
  loading.value = true
  try {
    const params: Parameters<typeof listRequestLogs>[0] = {
      page: filters.page,
      page_size: filters.pageSize,
    }
    if (auth.isSuperAdmin && filters.tenantId != null) {
      params.tenant_id = filters.tenantId
    }
    if (filters.apiKeyId != null) {
      params.api_key_id = filters.apiKeyId
    }
    if (filters.model.trim()) {
      params.model = filters.model.trim()
    }
    if (filters.status != null) {
      params.status = filters.status
    }
    if (filters.dateRange) {
      params.start = toDateTimeParam(filters.dateRange[0])
      params.end = toDateTimeParam(filters.dateRange[1])
    }

    const result = await listRequestLogs(params)
    records.value = result.records
    total.value = result.total
    setDebugData(result)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

async function openDetail(traceId: string) {
  detailLoading.value = true
  showDetail.value = true
  detail.value = null
  try {
    detail.value = await getRequestLog(traceId)
    setDebugData(detail.value)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载详情失败')
    showDetail.value = false
  } finally {
    detailLoading.value = false
  }
}

function handlePageChange(page: number) {
  filters.page = page
  loadData()
}

function handlePageSizeChange(pageSize: number) {
  filters.pageSize = pageSize
  filters.page = 1
  loadData()
}

function handleSearch() {
  filters.page = 1
  loadData()
}

watch(
  () => filters.tenantId,
  () => {
    filters.apiKeyId = null
  },
)

onMounted(() => {
  initDateRange()
  loadData()
})
</script>

<template>
  <div>
    <PageHeader title="请求日志" subtitle="Billing Engine 消费 Kafka BillingEvent 后批量写入 request_log" />

    <n-form inline label-placement="left" style="margin-bottom: 16px">
      <n-form-item v-if="auth.isSuperAdmin" label="租户">
        <TenantSelect v-model:value="filters.tenantId" style="width: 200px" />
      </n-form-item>
      <n-form-item label="API Key">
        <ApiKeySelect
          v-model:value="filters.apiKeyId"
          :tenant-id="apiKeyTenantId"
          :disabled="apiKeyTenantId <= 0"
          style="width: 220px"
        />
      </n-form-item>
      <n-form-item label="模型">
        <n-input v-model:value="filters.model" clearable placeholder="精确匹配 model_name" style="width: 160px" />
      </n-form-item>
      <n-form-item label="HTTP 状态">
        <n-input-number
          v-model:value="filters.status"
          clearable
          :min="100"
          :max="599"
          placeholder="如 200"
          style="width: 120px"
        />
      </n-form-item>
      <n-form-item label="时间范围">
        <n-date-picker v-model:value="filters.dateRange" type="datetimerange" clearable />
      </n-form-item>
      <n-form-item>
        <n-space>
          <n-button type="primary" :loading="loading" @click="handleSearch">查询</n-button>
        </n-space>
      </n-form-item>
    </n-form>

    <n-data-table
      :columns="columns"
      :data="records"
      :loading="loading"
      :pagination="{
        page: filters.page,
        pageSize: filters.pageSize,
        itemCount: total,
        showSizePicker: true,
        pageSizes: [10, 20, 50, 100],
        onUpdatePage: handlePageChange,
        onUpdatePageSize: handlePageSizeChange,
      }"
      :scroll-x="1400"
    />

    <n-modal
      v-model:show="showDetail"
      preset="card"
      title="请求详情"
      style="width: 640px"
      :mask-closable="true"
    >
      <n-descriptions v-if="detail" :column="2" bordered label-placement="left" size="small">
        <n-descriptions-item label="Trace ID" :span="2">{{ detail.traceId }}</n-descriptions-item>
        <n-descriptions-item label="模型">{{ detail.modelName ?? '-' }}</n-descriptions-item>
        <n-descriptions-item label="Provider">{{ detail.provider ?? '-' }}</n-descriptions-item>
        <n-descriptions-item label="API Key ID">{{ detail.apiKeyId ?? '-' }}</n-descriptions-item>
        <n-descriptions-item label="Key 前缀">{{ detail.apiKeyPrefix ?? '-' }}</n-descriptions-item>
        <n-descriptions-item label="渠道">
          {{ detail.channelName ?? (detail.channelId != null ? `#${detail.channelId}` : '-') }}
        </n-descriptions-item>
        <n-descriptions-item label="HTTP 状态">{{ detail.httpStatus ?? '-' }}</n-descriptions-item>
        <n-descriptions-item label="错误码">{{ detail.errorCode ?? '-' }}</n-descriptions-item>
        <n-descriptions-item label="流式">{{ detail.streaming ? '是' : '否' }}</n-descriptions-item>
        <n-descriptions-item label="Failover">{{ detail.failover ? '是' : '否' }}</n-descriptions-item>
        <n-descriptions-item label="Prompt Tokens">
          {{ formatTokenCount(detail.tokens.prompt) }}
        </n-descriptions-item>
        <n-descriptions-item label="Completion Tokens">
          {{ formatTokenCount(detail.tokens.completion) }}
        </n-descriptions-item>
        <n-descriptions-item label="Total Tokens">
          {{ formatTokenCount(detail.tokens.total) }}
        </n-descriptions-item>
        <n-descriptions-item label="TTFB (ms)">{{ detail.ttfbMs ?? '-' }}</n-descriptions-item>
        <n-descriptions-item label="耗时 (ms)">{{ detail.durationMs ?? '-' }}</n-descriptions-item>
        <n-descriptions-item label="创建时间" :span="2">
          {{ formatDateTime(detail.createdAt) }}
        </n-descriptions-item>
      </n-descriptions>
      <div v-else-if="detailLoading" style="padding: 24px; text-align: center">加载中…</div>
    </n-modal>

    <JsonPanel />
  </div>
</template>
