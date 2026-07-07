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
import { createAdminUser, deleteAdminUser, listAdminUsers, updateAdminUser } from '@/api/adminUsers'
import JsonPanel from '@/components/JsonPanel.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { AdminUserResponse } from '@/types/entities'
import { adminRoleOptions, entityStatusNameOptions, formatDateTime, statusOptions } from '@/utils/constants'

const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<AdminUserResponse[]>([])
const total = ref(0)
const showModal = ref(false)
const editing = ref<AdminUserResponse | null>(null)

const filters = reactive({
  role: null as string | null,
  status: null as number | null,
  pageNo: 1,
  pageSize: 20,
})

const form = reactive({
  username: '',
  password: '',
  role: 'TENANT_ADMIN' as 'SUPER_ADMIN' | 'TENANT_ADMIN',
  tenantId: null as number | null,
  status: 'ENABLED' as 'ENABLED' | 'DISABLED',
})

const columns: DataTableColumns<AdminUserResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '用户名', key: 'username' },
  { title: '角色', key: 'role' },
  { title: '租户 ID', key: 'tenantId' },
  {
    title: '状态',
    key: 'status',
    render: (row) => h(StatusTag, { status: row.status }),
  },
  { title: '最后登录', key: 'lastLoginAt', render: (row) => formatDateTime(row.lastLoginAt) },
  {
    title: '操作',
    key: 'actions',
    width: 160,
    render: (row) =>
      h(NSpace, null, {
        default: () => [
          h(NButton, { size: 'small', onClick: () => openEdit(row) }, { default: () => '编辑' }),
          h(NButton, { size: 'small', type: 'error', onClick: () => confirmDelete(row) }, { default: () => '删除' }),
        ],
      }),
  },
]

async function loadData() {
  loading.value = true
  try {
    const result = await listAdminUsers({
      role: filters.role ?? undefined,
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
  form.username = ''
  form.password = ''
  form.role = 'TENANT_ADMIN'
  form.tenantId = null
  form.status = 'ENABLED'
  showModal.value = true
}

function openEdit(row: AdminUserResponse) {
  editing.value = row
  form.username = row.username
  form.password = ''
  form.role = row.role
  form.tenantId = row.tenantId
  form.status = row.status === 1 ? 'ENABLED' : 'DISABLED'
  showModal.value = true
}

async function submitForm() {
  try {
    if (editing.value) {
      const data = await updateAdminUser(editing.value.id, {
        password: form.password || undefined,
        role: form.role,
        tenantId: form.tenantId ?? undefined,
        status: form.status,
      })
      setDebugData(data)
      message.success('更新成功')
    } else {
      const data = await createAdminUser({
        username: form.username,
        password: form.password,
        role: form.role,
        tenantId: form.tenantId ?? undefined,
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

function confirmDelete(row: AdminUserResponse) {
  dialog.warning({
    title: '确认删除',
    content: `确定删除 Admin 用户「${row.username}」？`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      await deleteAdminUser(row.id)
      message.success('已删除')
      await loadData()
    },
  })
}

onMounted(loadData)
</script>

<template>
  <div>
    <PageHeader title="Admin 用户">
      <template #actions>
        <n-button type="primary" @click="openCreate">新建用户</n-button>
      </template>
    </PageHeader>

    <n-space style="margin-bottom: 12px">
      <n-select v-model:value="filters.role" :options="adminRoleOptions" placeholder="角色" clearable style="width: 160px" />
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

    <n-modal v-model:show="showModal" preset="card" :title="editing ? '编辑 Admin 用户' : '新建 Admin 用户'" style="width: 480px">
      <n-form :model="form">
        <n-form-item label="用户名" required>
          <n-input v-model:value="form.username" :disabled="!!editing" />
        </n-form-item>
        <n-form-item :label="editing ? '新密码（留空不改）' : '密码'" :required="!editing">
          <n-input v-model:value="form.password" type="password" show-password-on="click" />
        </n-form-item>
        <n-form-item label="角色">
          <n-select v-model:value="form.role" :options="adminRoleOptions" />
        </n-form-item>
        <n-form-item v-if="form.role === 'TENANT_ADMIN'" label="租户" required>
          <TenantSelect v-model:value="form.tenantId" :clearable="false" />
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
