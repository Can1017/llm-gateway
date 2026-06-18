<script setup lang="ts">
import {
  NButton,
  NDataTable,
  NForm,
  NFormItem,
  NInput,
  NModal,
  NSpace,
  useDialog,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { h, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { createChannelKey, listChannelKeys, revokeChannelKey, rotateChannelKey } from '@/api/channelKeys'
import JsonPanel from '@/components/JsonPanel.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { ChannelApiKeyResponse } from '@/types/entities'
import { formatDateTime } from '@/utils/constants'

const route = useRoute()
const router = useRouter()
const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const channelId = Number(route.params.id)
const loading = ref(false)
const records = ref<ChannelApiKeyResponse[]>([])
const showCreate = ref(false)
const showRotate = ref(false)
const rotatingId = ref<number | null>(null)

const form = reactive({ name: '', upstreamKey: '' })
const rotateForm = reactive({ name: '', upstreamKey: '' })

const columns: DataTableColumns<ChannelApiKeyResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '名称', key: 'name' },
  { title: 'Key 前缀', key: 'keyPrefix' },
  {
    title: '状态',
    key: 'status',
    render: (row) => h(StatusTag, { status: row.status }),
  },
  { title: '过期时间', key: 'expiresAt', render: (row) => formatDateTime(row.expiresAt) },
  { title: '最后使用', key: 'lastUsedAt', render: (row) => formatDateTime(row.lastUsedAt) },
  {
    title: '操作',
    key: 'actions',
    width: 180,
    render: (row) =>
      h(NSpace, null, {
        default: () => [
          h(NButton, { size: 'small', onClick: () => openRotate(row) }, { default: () => '轮换' }),
          h(NButton, { size: 'small', type: 'error', onClick: () => confirmRevoke(row) }, { default: () => '吊销' }),
        ],
      }),
  },
]

async function loadData() {
  loading.value = true
  try {
    records.value = await listChannelKeys(channelId)
    setDebugData(records.value)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

async function handleCreate() {
  try {
    const data = await createChannelKey(channelId, {
      name: form.name,
      upstreamKey: form.upstreamKey,
    })
    setDebugData(data)
    message.success('渠道 Key 已创建')
    showCreate.value = false
    form.name = ''
    form.upstreamKey = ''
    await loadData()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '创建失败')
  }
}

function openRotate(row: ChannelApiKeyResponse) {
  rotatingId.value = row.id
  rotateForm.name = row.name
  rotateForm.upstreamKey = ''
  showRotate.value = true
}

async function handleRotate() {
  if (!rotatingId.value) return
  try {
    const data = await rotateChannelKey(channelId, rotatingId.value, {
      name: rotateForm.name,
      upstreamKey: rotateForm.upstreamKey,
    })
    setDebugData(data)
    message.success('轮换成功')
    showRotate.value = false
    await loadData()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '轮换失败')
  }
}

function confirmRevoke(row: ChannelApiKeyResponse) {
  dialog.warning({
    title: '确认吊销',
    content: `确定吊销 Key「${row.name}」？`,
    positiveText: '吊销',
    negativeText: '取消',
    onPositiveClick: async () => {
      await revokeChannelKey(channelId, row.id)
      message.success('已吊销')
      await loadData()
    },
  })
}

onMounted(loadData)
</script>

<template>
  <div>
    <PageHeader :title="`渠道 #${channelId} 上游密钥`">
      <template #actions>
        <n-button @click="router.push('/channels')">返回渠道</n-button>
        <n-button type="primary" @click="showCreate = true">新建密钥</n-button>
      </template>
    </PageHeader>

    <n-data-table :loading="loading" :columns="columns" :data="records" />

    <n-modal v-model:show="showCreate" preset="card" title="新建渠道密钥" style="width: 480px">
      <n-form :model="form">
        <n-form-item label="名称"><n-input v-model:value="form.name" /></n-form-item>
        <n-form-item label="上游 Key"><n-input v-model:value="form.upstreamKey" type="password" show-password-on="click" /></n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showCreate = false">取消</n-button>
          <n-button type="primary" @click="handleCreate">创建</n-button>
        </n-space>
      </template>
    </n-modal>

    <n-modal v-model:show="showRotate" preset="card" title="轮换渠道密钥" style="width: 480px">
      <n-form :model="rotateForm">
        <n-form-item label="名称"><n-input v-model:value="rotateForm.name" /></n-form-item>
        <n-form-item label="新上游 Key"><n-input v-model:value="rotateForm.upstreamKey" type="password" show-password-on="click" /></n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showRotate = false">取消</n-button>
          <n-button type="primary" @click="handleRotate">轮换</n-button>
        </n-space>
      </template>
    </n-modal>

    <JsonPanel />
  </div>
</template>
