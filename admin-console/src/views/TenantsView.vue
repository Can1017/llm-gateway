<script setup lang="ts">
import {
  NButton,
  NDataTable,
  NForm,
  NFormItem,
  NInput,
  NModal,
  NSelect,
  NSpace,
  useDialog,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { h, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { createTenant, deleteTenant, listTenants, updateTenant } from '@/api/tenants'
import JsonPanel from '@/components/JsonPanel.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { TenantResponse } from '@/types/entities'
import { entityStatusNameOptions, formatDateTime, statusOptions } from '@/utils/constants'

const router = useRouter()
const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<TenantResponse[]>([])
const total = ref(0)
const showModal = ref(false)
const editing = ref<TenantResponse | null>(null)

const filters = reactive({
  keyword: '',
  status: null as number | null,
  pageNo: 1,
  pageSize: 20,
})

const form = reactive({
  code: '',
  name: '',
  contactEmail: '',
  manager: '',
  status: 'ENABLED' as 'ENABLED' | 'DISABLED',
})

const columns: DataTableColumns<TenantResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '编码', key: 'code' },
  { title: '名称', key: 'name' },
  { title: '联系人邮箱', key: 'contactEmail' },
  { title: '负责人', key: 'manager' },
  {
    title: '状态',
    key: 'status',
    render: (row) => h(StatusTag, { status: row.status }),
  },
  {
    title: '创建时间',
    key: 'createdAt',
    render: (row) => formatDateTime(row.createdAt),
  },
  {
    title: '操作',
    key: 'actions',
    width: 220,
    render: (row) =>
      h(NSpace, null, {
        default: () => [
          h(NButton, { size: 'small', onClick: () => router.push(`/tenants/${row.id}`) }, { default: () => '详情' }),
          h(NButton, { size: 'small', onClick: () => openEdit(row) }, { default: () => '编辑' }),
          h(NButton, { size: 'small', type: 'error', onClick: () => confirmDelete(row) }, { default: () => '删除' }),
        ],
      }),
  },
]

async function loadData() {
  loading.value = true
  try {
    const result = await listTenants({
      keyword: filters.keyword || undefined,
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
  form.code = ''
  form.name = ''
  form.contactEmail = ''
  form.manager = ''
  form.status = 'ENABLED'
  showModal.value = true
}

function openEdit(row: TenantResponse) {
  editing.value = row
  form.code = row.code
  form.name = row.name
  form.contactEmail = row.contactEmail ?? ''
  form.manager = row.manager ?? ''
  form.status = row.status === 1 ? 'ENABLED' : 'DISABLED'
  showModal.value = true
}

async function submitForm() {
  try {
    if (editing.value) {
      const data = await updateTenant(editing.value.id, {
        name: form.name,
        contactEmail: form.contactEmail || undefined,
        manager: form.manager || undefined,
        status: form.status,
      })
      setDebugData(data)
      message.success('更新成功')
    } else {
      const data = await createTenant({
        code: form.code,
        name: form.name,
        contactEmail: form.contactEmail || undefined,
        manager: form.manager || undefined,
      })
      setDebugData(data)
      message.success('创建成功')
    }
    showModal.value = false
    await loadData()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '保存失败')
  }
}

function confirmDelete(row: TenantResponse) {
  dialog.warning({
    title: '确认删除',
    content: `确定删除租户「${row.name}」？`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      await deleteTenant(row.id)
      message.success('已删除')
      await loadData()
    },
  })
}

onMounted(loadData)
</script>

<template>
  <div>
    <PageHeader title="租户管理">
      <template #actions>
        <n-button type="primary" @click="openCreate">新建租户</n-button>
      </template>
    </PageHeader>

    <n-space style="margin-bottom: 12px">
      <n-input v-model:value="filters.keyword" placeholder="关键词" clearable style="width: 200px" />
      <n-select
        v-model:value="filters.status"
        :options="statusOptions"
        placeholder="状态"
        clearable
        style="width: 120px"
      />
      <n-button @click="() => { filters.pageNo = 1; loadData() }">查询</n-button>
    </n-space>

    <n-data-table
      :loading="loading"
      :columns="columns"
      :data="records"
      :pagination="{
        page: filters.pageNo,
        pageSize: filters.pageSize,
        itemCount: total,
        onChange: (p: number) => { filters.pageNo = p; loadData() },
        onUpdatePageSize: (s: number) => { filters.pageSize = s; filters.pageNo = 1; loadData() },
      }"
    />

    <n-modal v-model:show="showModal" preset="card" :title="editing ? '编辑租户' : '新建租户'" style="width: 480px">
      <n-form :model="form">
        <n-form-item label="编码" required>
          <n-input v-model:value="form.code" :disabled="!!editing" />
        </n-form-item>
        <n-form-item label="名称" required>
          <n-input v-model:value="form.name" />
        </n-form-item>
        <n-form-item label="联系人邮箱">
          <n-input v-model:value="form.contactEmail" />
        </n-form-item>
        <n-form-item label="负责人">
          <n-input v-model:value="form.manager" />
        </n-form-item>
        <n-form-item v-if="editing" label="状态">
          <n-select v-model:value="form.status" :options="entityStatusNameOptions" />
        </n-form-item>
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
