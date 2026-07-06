<script setup lang="ts">
import { NButton, NDataTable, NModal, NSpace, useMessage, type DataTableColumns } from 'naive-ui'
import { h, ref } from 'vue'
import { useRouter } from 'vue-router'
import StatusTag from '@/components/StatusTag.vue'
import type { ApiKeyResponse } from '@/types/entities'
import { formatDateTime } from '@/utils/constants'

const props = defineProps<{
  show: boolean
  title: string
  loadKeys: () => Promise<ApiKeyResponse[]>
}>()

const emit = defineEmits<{
  'update:show': [value: boolean]
}>()

const router = useRouter()
const message = useMessage()
const loading = ref(false)
const records = ref<ApiKeyResponse[]>([])

const columns: DataTableColumns<ApiKeyResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '名称', key: 'name' },
  { title: '前缀', key: 'keyPrefix' },
  {
    title: '状态',
    key: 'status',
    width: 80,
    render: (row) => h(StatusTag, { status: row.status }),
  },
  {
    title: '创建时间',
    key: 'createdAt',
    width: 160,
    render: (row) => formatDateTime(row.createdAt),
  },
  {
    title: '操作',
    key: 'actions',
    width: 100,
    render: (row) =>
      h(
        NButton,
        { size: 'small', onClick: () => router.push(`/keys/${row.id}`) },
        { default: () => '详情' },
      ),
  },
]

async function loadData() {
  loading.value = true
  try {
    records.value = await props.loadKeys()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载绑定 Key 失败')
  } finally {
    loading.value = false
  }
}

function handleShowUpdate(value: boolean) {
  emit('update:show', value)
  if (value) {
    loadData()
  }
}
</script>

<template>
  <n-modal
    :show="show"
    preset="card"
    :title="title"
    style="width: 720px"
    @update:show="handleShowUpdate"
  >
    <n-data-table :loading="loading" :columns="columns" :data="records" />
    <template #footer>
      <n-space justify="end">
        <n-button @click="emit('update:show', false)">关闭</n-button>
      </n-space>
    </template>
  </n-modal>
</template>
