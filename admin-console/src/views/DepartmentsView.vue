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
import { computed, h, onMounted, reactive, ref } from 'vue'
import { createDepartment, deleteDepartment, listDepartments, updateDepartment } from '@/api/departments'
import JsonPanel from '@/components/JsonPanel.vue'
import DepartmentSelect from '@/components/lookup/DepartmentSelect.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useAuthStore } from '@/stores/auth'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { DepartmentResponse } from '@/types/entities'
import { entityStatusNameOptions, formatDateTime, statusOptions } from '@/utils/constants'

const auth = useAuthStore()
const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<DepartmentResponse[]>([])
const total = ref(0)
const showModal = ref(false)
const editing = ref<DepartmentResponse | null>(null)

const defaultTenantId = computed(() => (auth.isSuperAdmin ? null : auth.tenantId))

const filters = reactive({
  tenantId: defaultTenantId.value as number | null,
  keyword: '',
  status: null as number | null,
  pageNo: 1,
  pageSize: 20,
})

const form = reactive({
  tenantId: defaultTenantId.value as number | null,
  parentId: null as number | null,
  code: '',
  name: '',
  status: 'ENABLED' as 'ENABLED' | 'DISABLED',
})

const columns: DataTableColumns<DepartmentResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '租户 ID', key: 'tenantId', width: 80 },
  { title: '编码', key: 'code' },
  { title: '名称', key: 'name' },
  { title: '父部门 ID', key: 'parentId' },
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
    const result = await listDepartments({
      tenantId: filters.tenantId ?? undefined,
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
  form.tenantId = filters.tenantId
  form.parentId = null
  form.code = ''
  form.name = ''
  form.status = 'ENABLED'
  showModal.value = true
}

function openEdit(row: DepartmentResponse) {
  editing.value = row
  form.tenantId = row.tenantId
  form.parentId = row.parentId
  form.code = row.code
  form.name = row.name
  form.status = row.status === 1 ? 'ENABLED' : 'DISABLED'
  showModal.value = true
}

async function submitForm() {
  try {
    if (editing.value) {
      const data = await updateDepartment(editing.value.id, {
        name: form.name,
        parentId: form.parentId ?? undefined,
        status: form.status,
      })
      setDebugData(data)
      message.success('更新成功')
    } else {
      const data = await createDepartment({
        tenantId: form.tenantId ?? undefined,
        parentId: form.parentId ?? undefined,
        code: form.code,
        name: form.name,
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

function confirmDelete(row: DepartmentResponse) {
  dialog.warning({
    title: '确认删除',
    content: `确定删除部门「${row.name}」？`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      await deleteDepartment(row.id)
      message.success('已删除')
      await loadData()
    },
  })
}

onMounted(loadData)
</script>

<template>
  <div>
    <PageHeader title="部门管理">
      <template #actions>
        <n-button type="primary" @click="openCreate">新建部门</n-button>
      </template>
    </PageHeader>

    <n-space style="margin-bottom: 12px">
      <TenantSelect
        v-if="auth.isSuperAdmin"
        v-model:value="filters.tenantId"
        placeholder="选择租户"
        style="width: 220px"
      />
      <n-input v-model:value="filters.keyword" placeholder="关键词" clearable style="width: 200px" />
      <n-select v-model:value="filters.status" :options="statusOptions" placeholder="状态" clearable style="width: 120px" />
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

    <n-modal v-model:show="showModal" preset="card" :title="editing ? '编辑部门' : '新建部门'" style="width: 480px">
      <n-form :model="form">
        <n-form-item v-if="auth.isSuperAdmin && !editing" label="租户" required>
          <TenantSelect v-model:value="form.tenantId" :clearable="false" />
        </n-form-item>
        <n-form-item label="编码" required>
          <n-input v-model:value="form.code" :disabled="!!editing" />
        </n-form-item>
        <n-form-item label="名称" required>
          <n-input v-model:value="form.name" />
        </n-form-item>
        <n-form-item label="父部门">
          <DepartmentSelect
            v-model:value="form.parentId"
            :tenant-id="form.tenantId ?? auth.tenantId"
            placeholder="留空为顶级部门"
          />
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
