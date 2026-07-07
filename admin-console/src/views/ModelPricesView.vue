<script setup lang="ts">
import {
  NButton,
  NDataTable,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NSelect,
  NSpace,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { h, onMounted, reactive, ref } from 'vue'
import { createModelPrice, listModelPrices, updateModelPrice } from '@/api/modelPrices'
import JsonPanel from '@/components/JsonPanel.vue'
import ChannelSelect from '@/components/lookup/ChannelSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { ModelPriceResponse } from '@/types/entities'
import { entityStatusNameOptions, statusOptions } from '@/utils/constants'

const message = useMessage()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<ModelPriceResponse[]>([])
const total = ref(0)
const showModal = ref(false)
const editing = ref<ModelPriceResponse | null>(null)

const filters = reactive({
  modelName: '',
  channelId: null as number | null,
  status: null as number | null,
  pageNo: 1,
  pageSize: 20,
})

const form = reactive({
  modelName: '',
  channelId: null as number | null,
  promptPricePer1m: 0,
  promptPriceCacheHitPer1m: 0,
  promptPriceCacheWritePer1m: 0,
  completionPricePer1m: 0,
  currency: 'CNY',
  status: 'ENABLED' as 'ENABLED' | 'DISABLED',
})

const columns: DataTableColumns<ModelPriceResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '模型', key: 'modelName' },
  { title: '渠道 ID', key: 'channelId', width: 90, render: (row) => row.channelId ?? '—' },
  { title: 'Miss/1M', key: 'promptPricePer1m', width: 90 },
  { title: 'Hit/1M', key: 'promptPriceCacheHitPer1m', width: 90 },
  { title: 'Write/1M', key: 'promptPriceCacheWritePer1m', width: 90 },
  { title: 'Completion/1M', key: 'completionPricePer1m', width: 110 },
  { title: '币种', key: 'currency', width: 70 },
  {
    title: '状态',
    key: 'status',
    render: (row) => h(StatusTag, { status: row.status }),
  },
  {
    title: '操作',
    key: 'actions',
    width: 100,
    render: (row) =>
      h(NButton, { size: 'small', onClick: () => openEdit(row) }, { default: () => '编辑' }),
  },
]

async function loadData() {
  loading.value = true
  try {
    const result = await listModelPrices({
      modelName: filters.modelName || undefined,
      channelId: filters.channelId ?? undefined,
      status: filters.status ?? undefined,
      pageNo: filters.pageNo,
      pageSize: filters.pageSize,
    })
    records.value = result.records
    total.value = result.total
    setDebugData(result)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = null
  Object.assign(form, {
    modelName: '',
    channelId: null,
    promptPricePer1m: 0,
    promptPriceCacheHitPer1m: 0,
    promptPriceCacheWritePer1m: 0,
    completionPricePer1m: 0,
    currency: 'CNY',
    status: 'ENABLED',
  })
  showModal.value = true
}

function openEdit(row: ModelPriceResponse) {
  editing.value = row
  Object.assign(form, {
    modelName: row.modelName,
    channelId: row.channelId,
    promptPricePer1m: row.promptPricePer1m,
    promptPriceCacheHitPer1m: row.promptPriceCacheHitPer1m,
    promptPriceCacheWritePer1m: row.promptPriceCacheWritePer1m,
    completionPricePer1m: row.completionPricePer1m,
    currency: row.currency,
    status: row.status === 1 ? 'ENABLED' : 'DISABLED',
  })
  showModal.value = true
}

async function submitForm() {
  if (!form.modelName) {
    message.warning('请填写模型名')
    return
  }
  try {
    const payload = {
      ...form,
      channelId: form.channelId ?? undefined,
    }
    if (editing.value) {
      const data = await updateModelPrice(editing.value.id, payload)
      setDebugData(data)
      message.success('更新成功')
    } else {
      const data = await createModelPrice(payload)
      setDebugData(data)
      message.success('创建成功')
    }
    showModal.value = false
    await loadData()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '保存失败')
  }
}

onMounted(loadData)
</script>

<template>
  <div>
    <PageHeader title="模型定价">
      <template #actions>
        <n-button type="primary" @click="openCreate">新建定价</n-button>
      </template>
    </PageHeader>

    <n-space style="margin-bottom: 12px">
      <n-input v-model:value="filters.modelName" placeholder="模型名" clearable style="width: 160px" />
      <ChannelSelect v-model:value="filters.channelId" placeholder="选择渠道" style="width: 220px" />
      <n-select v-model:value="filters.status" :options="statusOptions" placeholder="状态" clearable style="width: 120px" />
      <n-button @click="() => { filters.pageNo = 1; loadData() }">查询</n-button>
    </n-space>

    <n-data-table :loading="loading" :columns="columns" :data="records" :pagination="{
      page: filters.pageNo,
      pageSize: filters.pageSize,
      itemCount: total,
      onChange: (p: number) => { filters.pageNo = p; loadData() },
      onUpdatePageSize: (s: number) => { filters.pageSize = s; filters.pageNo = 1; loadData() },
    }" />

    <n-modal v-model:show="showModal" preset="card" :title="editing ? '编辑定价' : '新建定价'" style="width: 520px">
      <n-form :model="form" label-placement="left" label-width="150">
        <n-form-item label="模型名" required><n-input v-model:value="form.modelName" /></n-form-item>
        <n-form-item label="渠道">
          <ChannelSelect
            v-model:value="form.channelId"
            placeholder="能力模型留空"
          />
        </n-form-item>
        <n-form-item label="Prompt Miss/1M"><n-input-number v-model:value="form.promptPricePer1m" :min="0" style="width: 100%" /></n-form-item>
        <n-form-item label="Cache Hit/1M"><n-input-number v-model:value="form.promptPriceCacheHitPer1m" :min="0" style="width: 100%" /></n-form-item>
        <n-form-item label="Cache Write/1M"><n-input-number v-model:value="form.promptPriceCacheWritePer1m" :min="0" style="width: 100%" /></n-form-item>
        <n-form-item label="Completion/1M"><n-input-number v-model:value="form.completionPricePer1m" :min="0" style="width: 100%" /></n-form-item>
        <n-form-item label="币种"><n-input v-model:value="form.currency" /></n-form-item>
        <n-form-item label="状态"><n-select v-model:value="form.status" :options="entityStatusNameOptions" /></n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showModal = false">取消</n-button>
          <n-button type="primary" @click="submitForm">保存</n-button>
        </n-space>
      </template>
    </n-modal>

    <JsonPanel />
  </div>
</template>
