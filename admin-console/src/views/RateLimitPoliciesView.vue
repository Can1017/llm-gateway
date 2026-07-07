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
import { computed, h, onMounted, reactive, ref } from 'vue'
import {
  createRateLimitPolicy,
  listRateLimitPolicies,
  listRateLimitPolicyKeys,
  updateRateLimitPolicy,
} from '@/api/rateLimitPolicies'
import JsonPanel from '@/components/JsonPanel.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import PolicyBoundKeysModal from '@/components/PolicyBoundKeysModal.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useAuthStore } from '@/stores/auth'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { RateLimitPolicyResponse } from '@/types/entities'
import { ENTITY_STATUS, formatDateTime, statusOptions } from '@/utils/constants'

const auth = useAuthStore()
const message = useMessage()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<RateLimitPolicyResponse[]>([])
const total = ref(0)
const showModal = ref(false)
const showBoundKeys = ref(false)
const boundPolicy = ref<RateLimitPolicyResponse | null>(null)
const editing = ref<RateLimitPolicyResponse | null>(null)

const defaultTenantId = computed(() => (auth.isSuperAdmin ? null : auth.tenantId))

const filters = reactive({
  tenantId: defaultTenantId.value as number | null,
  keyword: '',
  isEnabled: null as number | null,
  pageNo: 1,
  pageSize: 20,
})

const form = reactive({
  tenantId: defaultTenantId.value as number | null,
  name: '',
  rpmLimit: null as number | null,
  tpmLimit: null as number | null,
  dailyReqLimit: null as number | null,
  dailyTokLimit: null as number | null,
  concurrentLimit: 0 as number | null,
  isEnabled: ENTITY_STATUS.ENABLED as number,
})

const columns: DataTableColumns<RateLimitPolicyResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '租户 ID', key: 'tenantId', width: 80 },
  { title: '名称', key: 'name' },
  { title: 'RPM', key: 'rpmLimit', width: 80 },
  { title: 'TPM', key: 'tpmLimit', width: 90 },
  { title: '日请求', key: 'dailyReqLimit', width: 90 },
  { title: '日 Token', key: 'dailyTokLimit', width: 90 },
  { title: '并发', key: 'concurrentLimit', width: 70 },
  {
    title: '状态',
    key: 'isEnabled',
    width: 80,
    render: (row) => h(StatusTag, { status: row.isEnabled }),
  },
  {
    title: '更新时间',
    key: 'updatedAt',
    width: 160,
    render: (row) => formatDateTime(row.updatedAt),
  },
  {
    title: '操作',
    key: 'actions',
    width: 180,
    render: (row) =>
      h(NSpace, null, {
        default: () => [
          h(NButton, { size: 'small', onClick: () => openBoundKeys(row) }, { default: () => '绑定 Key' }),
          h(NButton, { size: 'small', onClick: () => openEdit(row) }, { default: () => '编辑' }),
        ],
      }),
  },
]

function openBoundKeys(row: RateLimitPolicyResponse) {
  boundPolicy.value = row
  showBoundKeys.value = true
}

function loadBoundKeys() {
  if (!boundPolicy.value) {
    return Promise.resolve([])
  }
  return listRateLimitPolicyKeys(boundPolicy.value.id)
}

async function loadData() {
  loading.value = true
  try {
    const result = await listRateLimitPolicies({
      tenantId: filters.tenantId ?? undefined,
      keyword: filters.keyword || undefined,
      isEnabled: filters.isEnabled ?? undefined,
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
  form.tenantId = filters.tenantId ?? auth.tenantId
  form.name = ''
  form.rpmLimit = null
  form.tpmLimit = null
  form.dailyReqLimit = null
  form.dailyTokLimit = null
  form.concurrentLimit = 0
  form.isEnabled = ENTITY_STATUS.ENABLED
  showModal.value = true
}

function openEdit(row: RateLimitPolicyResponse) {
  editing.value = row
  form.tenantId = row.tenantId
  form.name = row.name
  form.rpmLimit = row.rpmLimit
  form.tpmLimit = row.tpmLimit
  form.dailyReqLimit = row.dailyReqLimit
  form.dailyTokLimit = row.dailyTokLimit
  form.concurrentLimit = row.concurrentLimit
  form.isEnabled = row.isEnabled
  showModal.value = true
}

async function submitForm() {
  if (!form.name.trim()) {
    message.warning('请输入策略名称')
    return
  }
  try {
    if (editing.value) {
      const data = await updateRateLimitPolicy(editing.value.id, {
        name: form.name.trim(),
        rpmLimit: form.rpmLimit ?? undefined,
        tpmLimit: form.tpmLimit ?? undefined,
        dailyReqLimit: form.dailyReqLimit ?? undefined,
        dailyTokLimit: form.dailyTokLimit ?? undefined,
        concurrentLimit: form.concurrentLimit ?? undefined,
        isEnabled: form.isEnabled,
      })
      setDebugData(data)
      message.success('更新成功')
    } else {
      if (!form.tenantId) {
        message.warning('请选择租户')
        return
      }
      const data = await createRateLimitPolicy({
        tenantId: form.tenantId,
        name: form.name.trim(),
        rpmLimit: form.rpmLimit ?? undefined,
        tpmLimit: form.tpmLimit ?? undefined,
        dailyReqLimit: form.dailyReqLimit ?? undefined,
        dailyTokLimit: form.dailyTokLimit ?? undefined,
        concurrentLimit: form.concurrentLimit ?? undefined,
        isEnabled: form.isEnabled,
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

onMounted(loadData)
</script>

<template>
  <div>
    <PageHeader title="限流策略" subtitle="租户级 RPM/TPM/日额度策略组，可绑定到 Gateway API Key">
      <template #actions>
        <n-button type="primary" @click="openCreate">新建策略</n-button>
      </template>
    </PageHeader>

    <n-space style="margin-bottom: 12px">
      <TenantSelect
        v-if="auth.isSuperAdmin"
        v-model:value="filters.tenantId"
        placeholder="选择租户"
        style="width: 220px"
      />
      <n-input v-model:value="filters.keyword" placeholder="策略名称" clearable style="width: 200px" />
      <n-select
        v-model:value="filters.isEnabled"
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

    <n-modal
      v-model:show="showModal"
      preset="card"
      :title="editing ? '编辑限流策略' : '新建限流策略'"
      style="width: 520px"
    >
      <n-form :model="form" label-placement="left" label-width="110">
        <n-form-item v-if="!editing && auth.isSuperAdmin" label="租户" required>
          <TenantSelect v-model:value="form.tenantId" :clearable="false" />
        </n-form-item>
        <n-form-item label="名称" required>
          <n-input v-model:value="form.name" />
        </n-form-item>
        <n-form-item label="RPM 上限">
          <n-input-number v-model:value="form.rpmLimit" :min="1" clearable style="width: 100%" />
        </n-form-item>
        <n-form-item label="TPM 上限">
          <n-input-number v-model:value="form.tpmLimit" :min="1" clearable style="width: 100%" />
        </n-form-item>
        <n-form-item label="日请求上限">
          <n-input-number v-model:value="form.dailyReqLimit" :min="0" clearable style="width: 100%" />
        </n-form-item>
        <n-form-item label="日 Token 上限">
          <n-input-number v-model:value="form.dailyTokLimit" :min="0" clearable style="width: 100%" />
        </n-form-item>
        <n-form-item label="并发上限">
          <n-input-number v-model:value="form.concurrentLimit" :min="0" style="width: 100%" />
        </n-form-item>
        <n-form-item label="状态">
          <n-select v-model:value="form.isEnabled" :options="statusOptions" />
        </n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showModal = false">取消</n-button>
          <n-button type="primary" @click="submitForm">保存</n-button>
        </n-space>
      </template>
    </n-modal>

    <PolicyBoundKeysModal
      v-model:show="showBoundKeys"
      :title="boundPolicy ? `绑定 Key：${boundPolicy.name}` : '绑定 Key'"
      :load-keys="loadBoundKeys"
    />

    <JsonPanel />
  </div>
</template>
