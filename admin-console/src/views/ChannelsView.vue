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
  useDialog,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { h, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { createChannel, deleteChannel, listChannels, updateChannel } from '@/api/channels'
import JsonPanel from '@/components/JsonPanel.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { ChannelResponse } from '@/types/entities'
import { entityStatusNameOptions, statusOptions } from '@/utils/constants'

const router = useRouter()
const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<ChannelResponse[]>([])
const total = ref(0)
const showModal = ref(false)
const editing = ref<ChannelResponse | null>(null)

const filters = reactive({
  provider: '',
  status: null as number | null,
  pageNo: 1,
  pageSize: 20,
})

const form = reactive({
  name: '',
  provider: '',
  baseUrl: '',
  weight: 100,
  priority: 0,
  firstChunkTimeoutMs: 5000,
  connectTimeoutMs: 3000,
  readTimeoutMs: 60000,
  healthCheckPath: '',
  status: 'ENABLED' as 'ENABLED' | 'DISABLED',
})

const columns: DataTableColumns<ChannelResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '名称', key: 'name' },
  { title: 'Provider', key: 'provider' },
  { title: 'Base URL', key: 'baseUrl', ellipsis: { tooltip: true } },
  { title: '权重', key: 'weight', width: 70 },
  { title: '优先级', key: 'priority', width: 70 },
  {
    title: '状态',
    key: 'status',
    render: (row) => h(StatusTag, { status: row.status }),
  },
  {
    title: '操作',
    key: 'actions',
    width: 240,
    render: (row) =>
      h(NSpace, null, {
        default: () => [
          h(NButton, { size: 'small', onClick: () => router.push(`/channels/${row.id}/keys`) }, { default: () => '密钥' }),
          h(NButton, { size: 'small', onClick: () => openEdit(row) }, { default: () => '编辑' }),
          h(NButton, { size: 'small', type: 'error', onClick: () => confirmDelete(row) }, { default: () => '删除' }),
        ],
      }),
  },
]

async function loadData() {
  loading.value = true
  try {
    const result = await listChannels({
      provider: filters.provider || undefined,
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
    name: '',
    provider: 'openai',
    baseUrl: 'https://api.openai.com',
    weight: 100,
    priority: 0,
    firstChunkTimeoutMs: 5000,
    connectTimeoutMs: 3000,
    readTimeoutMs: 60000,
    healthCheckPath: '/v1/models',
    status: 'ENABLED',
  })
  showModal.value = true
}

function openEdit(row: ChannelResponse) {
  editing.value = row
  Object.assign(form, {
    name: row.name,
    provider: row.provider,
    baseUrl: row.baseUrl,
    weight: row.weight,
    priority: row.priority,
    firstChunkTimeoutMs: row.firstChunkTimeoutMs,
    connectTimeoutMs: row.connectTimeoutMs,
    readTimeoutMs: row.readTimeoutMs,
    healthCheckPath: row.healthCheckPath ?? '',
    status: row.status === 1 ? 'ENABLED' : 'DISABLED',
  })
  showModal.value = true
}

async function submitForm() {
  try {
    const payload = {
      name: form.name,
      provider: form.provider,
      baseUrl: form.baseUrl,
      weight: form.weight,
      priority: form.priority,
      firstChunkTimeoutMs: form.firstChunkTimeoutMs,
      connectTimeoutMs: form.connectTimeoutMs,
      readTimeoutMs: form.readTimeoutMs,
      healthCheckPath: form.healthCheckPath || undefined,
      status: form.status,
    }
    if (editing.value) {
      const data = await updateChannel(editing.value.id, payload)
      setDebugData(data)
      message.success('更新成功')
    } else {
      const data = await createChannel(payload)
      setDebugData(data)
      message.success('创建成功')
    }
    showModal.value = false
    await loadData()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '保存失败')
  }
}

function confirmDelete(row: ChannelResponse) {
  dialog.warning({
    title: '确认删除',
    content: `确定删除渠道「${row.name}」？`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      await deleteChannel(row.id)
      message.success('已删除')
      await loadData()
    },
  })
}

onMounted(loadData)
</script>

<template>
  <div>
    <PageHeader title="渠道管理">
      <template #actions>
        <n-button type="primary" @click="openCreate">新建渠道</n-button>
      </template>
    </PageHeader>

    <n-space style="margin-bottom: 12px">
      <n-input v-model:value="filters.provider" placeholder="Provider" clearable style="width: 160px" />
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

    <n-modal v-model:show="showModal" preset="card" :title="editing ? '编辑渠道' : '新建渠道'" style="width: 560px">
      <n-form :model="form" label-placement="left" label-width="140">
        <n-form-item label="名称"><n-input v-model:value="form.name" /></n-form-item>
        <n-form-item label="Provider"><n-input v-model:value="form.provider" /></n-form-item>
        <n-form-item label="Base URL"><n-input v-model:value="form.baseUrl" /></n-form-item>
        <n-form-item label="权重"><n-input-number v-model:value="form.weight" :min="1" style="width: 100%" /></n-form-item>
        <n-form-item label="优先级"><n-input-number v-model:value="form.priority" :min="0" style="width: 100%" /></n-form-item>
        <n-form-item label="首包超时(ms)"><n-input-number v-model:value="form.firstChunkTimeoutMs" :min="1" style="width: 100%" /></n-form-item>
        <n-form-item label="连接超时(ms)"><n-input-number v-model:value="form.connectTimeoutMs" :min="1" style="width: 100%" /></n-form-item>
        <n-form-item label="读超时(ms)"><n-input-number v-model:value="form.readTimeoutMs" :min="1" style="width: 100%" /></n-form-item>
        <n-form-item label="健康检查路径"><n-input v-model:value="form.healthCheckPath" /></n-form-item>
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
