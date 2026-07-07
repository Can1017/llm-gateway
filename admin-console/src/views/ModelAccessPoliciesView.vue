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
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { computed, h, onMounted, reactive, ref } from 'vue'
import {
  createModelAccessPolicy,
  listModelAccessPolicies,
  listModelAccessPolicyKeys,
  updateModelAccessPolicy,
} from '@/api/modelAccessPolicies'
import JsonPanel from '@/components/JsonPanel.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import PolicyBoundKeysModal from '@/components/PolicyBoundKeysModal.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useAuthStore } from '@/stores/auth'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { ModelAccessPolicyResponse } from '@/types/entities'
import {
  ENTITY_STATUS,
  formatDateTime,
  formatModelList,
  parseModelList,
  statusOptions,
} from '@/utils/constants'

const auth = useAuthStore()
const message = useMessage()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<ModelAccessPolicyResponse[]>([])
const total = ref(0)
const showModal = ref(false)
const showBoundKeys = ref(false)
const boundPolicy = ref<ModelAccessPolicyResponse | null>(null)
const editing = ref<ModelAccessPolicyResponse | null>(null)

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
  allowedModelsText: '',
  deniedModelsText: '',
  isEnabled: ENTITY_STATUS.ENABLED as number,
})

const columns: DataTableColumns<ModelAccessPolicyResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '租户 ID', key: 'tenantId', width: 80 },
  { title: '名称', key: 'name' },
  {
    title: '允许模型',
    key: 'allowedModels',
    ellipsis: { tooltip: true },
    render: (row) => formatModelList(row.allowedModels),
  },
  {
    title: '拒绝模型',
    key: 'deniedModels',
    ellipsis: { tooltip: true },
    render: (row) => formatModelList(row.deniedModels),
  },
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

function openBoundKeys(row: ModelAccessPolicyResponse) {
  boundPolicy.value = row
  showBoundKeys.value = true
}

function loadBoundKeys() {
  if (!boundPolicy.value) {
    return Promise.resolve([])
  }
  return listModelAccessPolicyKeys(boundPolicy.value.id)
}

async function loadData() {
  loading.value = true
  try {
    const result = await listModelAccessPolicies({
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
  form.allowedModelsText = ''
  form.deniedModelsText = ''
  form.isEnabled = ENTITY_STATUS.ENABLED
  showModal.value = true
}

function openEdit(row: ModelAccessPolicyResponse) {
  editing.value = row
  form.tenantId = row.tenantId
  form.name = row.name
  form.allowedModelsText = row.allowedModels.join('\n')
  form.deniedModelsText = row.deniedModels?.join('\n') ?? ''
  form.isEnabled = row.isEnabled
  showModal.value = true
}

async function submitForm() {
  if (!form.name.trim()) {
    message.warning('请输入策略名称')
    return
  }
  const allowedModels = parseModelList(form.allowedModelsText)
  if (!allowedModels.length) {
    message.warning('请至少填写一个允许模型')
    return
  }
  const deniedModels = parseModelList(form.deniedModelsText)

  try {
    if (editing.value) {
      const data = await updateModelAccessPolicy(editing.value.id, {
        name: form.name.trim(),
        allowedModels,
        deniedModels,
        isEnabled: form.isEnabled,
      })
      setDebugData(data)
      message.success('更新成功')
    } else {
      if (!form.tenantId) {
        message.warning('请选择租户')
        return
      }
      const data = await createModelAccessPolicy({
        tenantId: form.tenantId,
        name: form.name.trim(),
        allowedModels,
        deniedModels: deniedModels.length ? deniedModels : undefined,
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
    <PageHeader title="模型访问策略" subtitle="租户级模型白名单/黑名单策略组，可绑定到 Gateway API Key">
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
      :title="editing ? '编辑模型访问策略' : '新建模型访问策略'"
      style="width: 560px"
    >
      <n-form :model="form" label-placement="left" label-width="110">
        <n-form-item v-if="!editing && auth.isSuperAdmin" label="租户" required>
          <TenantSelect v-model:value="form.tenantId" :clearable="false" />
        </n-form-item>
        <n-form-item label="名称" required>
          <n-input v-model:value="form.name" />
        </n-form-item>
        <n-form-item label="允许模型" required>
          <n-input
            v-model:value="form.allowedModelsText"
            type="textarea"
            placeholder="每行一个模型名，或用逗号分隔"
            :rows="4"
          />
        </n-form-item>
        <n-form-item label="拒绝模型">
          <n-input
            v-model:value="form.deniedModelsText"
            type="textarea"
            placeholder="可选，每行一个模型名"
            :rows="3"
          />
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
