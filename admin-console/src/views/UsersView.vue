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
import { computed, h, onMounted, reactive, ref } from 'vue'
import { createUser, deleteUser, getUserBalance, listUsers, topUpUserBalance, updateUser } from '@/api/users'
import JsonPanel from '@/components/JsonPanel.vue'
import DepartmentSelect from '@/components/lookup/DepartmentSelect.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useAuthStore } from '@/stores/auth'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { BalanceResponse, InternalUserResponse } from '@/types/entities'
import {
  entityStatusNameOptions,
  formatBalanceCny,
  formatDateTime,
  statusOptions,
  userTypeOptions,
} from '@/utils/constants'

const auth = useAuthStore()
const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<InternalUserResponse[]>([])
const total = ref(0)
const showModal = ref(false)
const showBalanceModal = ref(false)
const editing = ref<InternalUserResponse | null>(null)
const balanceUser = ref<InternalUserResponse | null>(null)
const userBalance = ref<BalanceResponse | null>(null)
const topUpAmount = ref<number | null>(null)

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
  username: '',
  displayName: '',
  email: '',
  userType: 'EMPLOYEE' as 'EMPLOYEE' | 'APPLICATION',
  departmentId: null as number | null,
  status: 'ENABLED' as 'ENABLED' | 'DISABLED',
})

const columns: DataTableColumns<InternalUserResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '租户 ID', key: 'tenantId', width: 80 },
  { title: '用户名', key: 'username' },
  { title: '显示名', key: 'displayName' },
  { title: '类型', key: 'userType' },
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
    width: 260,
    render: (row) =>
      h(NSpace, null, {
        default: () => [
          h(NButton, { size: 'small', onClick: () => openBalance(row) }, { default: () => '余额' }),
          h(NButton, { size: 'small', onClick: () => openEdit(row) }, { default: () => '编辑' }),
          h(NButton, { size: 'small', type: 'error', onClick: () => confirmDelete(row) }, { default: () => '删除' }),
        ],
      }),
  },
]

async function loadData() {
  loading.value = true
  try {
    const result = await listUsers({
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
  form.username = ''
  form.displayName = ''
  form.email = ''
  form.userType = 'EMPLOYEE'
  form.departmentId = null
  form.status = 'ENABLED'
  showModal.value = true
}

function openEdit(row: InternalUserResponse) {
  editing.value = row
  form.tenantId = row.tenantId
  form.username = row.username
  form.displayName = row.displayName ?? ''
  form.email = row.email ?? ''
  form.userType = row.userType
  form.departmentId = row.departmentId
  form.status = row.status === 1 ? 'ENABLED' : 'DISABLED'
  showModal.value = true
}

async function submitForm() {
  try {
    if (editing.value) {
      const data = await updateUser(editing.value.id, {
        displayName: form.displayName || undefined,
        email: form.email || undefined,
        userType: form.userType,
        departmentId: form.departmentId ?? undefined,
        status: form.status,
      })
      setDebugData(data)
      message.success('更新成功')
    } else {
      const data = await createUser({
        tenantId: form.tenantId ?? undefined,
        username: form.username,
        displayName: form.displayName || undefined,
        email: form.email || undefined,
        userType: form.userType,
        departmentId: form.departmentId ?? undefined,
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

async function openBalance(row: InternalUserResponse) {
  balanceUser.value = row
  userBalance.value = null
  try {
    userBalance.value = await getUserBalance(row.id)
    setDebugData(userBalance.value)
    showBalanceModal.value = true
  } catch (e) {
    message.error(e instanceof Error ? e.message : '查询余额失败')
  }
}

async function handleTopUp() {
  if (!balanceUser.value || !topUpAmount.value || topUpAmount.value <= 0) {
    message.warning('请输入有效充值金额')
    return
  }
  try {
    userBalance.value = await topUpUserBalance(balanceUser.value.id, { amountUnits: topUpAmount.value })
    setDebugData(userBalance.value)
    message.success('充值成功')
  } catch (e) {
    message.error(e instanceof Error ? e.message : '充值失败')
  }
}

function confirmDelete(row: InternalUserResponse) {
  dialog.warning({
    title: '确认删除',
    content: `确定删除用户「${row.username}」？`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      await deleteUser(row.id)
      message.success('已删除')
      await loadData()
    },
  })
}

onMounted(loadData)
</script>

<template>
  <div>
    <PageHeader title="内部用户">
      <template #actions>
        <n-button type="primary" @click="openCreate">新建用户</n-button>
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

    <n-modal v-model:show="showModal" preset="card" :title="editing ? '编辑用户' : '新建用户'" style="width: 480px">
      <n-form :model="form">
        <n-form-item v-if="auth.isSuperAdmin && !editing" label="租户" required>
          <TenantSelect v-model:value="form.tenantId" :clearable="false" />
        </n-form-item>
        <n-form-item label="用户名" required>
          <n-input v-model:value="form.username" :disabled="!!editing" />
        </n-form-item>
        <n-form-item label="显示名">
          <n-input v-model:value="form.displayName" />
        </n-form-item>
        <n-form-item label="邮箱">
          <n-input v-model:value="form.email" />
        </n-form-item>
        <n-form-item label="类型">
          <n-select v-model:value="form.userType" :options="userTypeOptions" />
        </n-form-item>
        <n-form-item label="部门">
          <DepartmentSelect
            v-model:value="form.departmentId"
            :tenant-id="form.tenantId ?? auth.tenantId"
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

    <n-modal v-model:show="showBalanceModal" preset="card" title="用户余额" style="width: 420px">
      <p v-if="balanceUser">用户：{{ balanceUser.username }} (ID: {{ balanceUser.id }})</p>
      <p>可用余额：{{ userBalance?.balanceUnits ?? 0 }} units</p>
      <p v-if="userBalance">
        约合 {{ userBalance.currency }}：{{ formatBalanceCny(userBalance.balanceUnits) }}
      </p>
      <p>冻结：{{ userBalance?.frozenUnits ?? 0 }} units</p>
      <p v-if="userBalance?.updatedAt" class="hint">
        账本更新时间 {{ formatDateTime(userBalance.updatedAt) }}；可用余额来自 Redis 实时快照。
      </p>
      <n-space style="margin-top: 12px">
        <n-input-number v-model:value="topUpAmount" :min="1" placeholder="充值 units" />
        <n-button type="primary" @click="handleTopUp">充值</n-button>
      </n-space>
    </n-modal>

    <JsonPanel />
  </div>
</template>

<style scoped>
.hint {
  margin-top: 8px;
  font-size: 12px;
  color: #888;
}
</style>
