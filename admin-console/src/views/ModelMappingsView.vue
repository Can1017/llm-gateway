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
import {
  createModelMapping,
  deleteModelMapping,
  listModelMappings,
  updateModelMapping,
} from '@/api/modelMappings'
import JsonPanel from '@/components/JsonPanel.vue'
import ChannelSelect from '@/components/lookup/ChannelSelect.vue'
import TenantSelect from '@/components/lookup/TenantSelect.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type { ModelMappingResponse } from '@/types/entities'
import { entityStatusNameOptions, modelTypeLabel, modelTypeOptions, statusOptions } from '@/utils/constants'

const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<ModelMappingResponse[]>([])
const total = ref(0)
const showModal = ref(false)
const editing = ref<ModelMappingResponse | null>(null)

const filters = reactive({
  gatewayModelName: '',
  modelType: null as string | null,
  channelId: null as number | null,
  status: null as number | null,
  pageNo: 1,
  pageSize: 20,
})

const form = reactive({
  tenantId: null as number | null,
  gatewayModelName: '',
  channelId: null as number | null,
  upstreamModelName: '',
  weight: 100,
  canaryPercent: 0,
  status: 'ENABLED' as 'ENABLED' | 'DISABLED',
})

const columns: DataTableColumns<ModelMappingResponse> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: 'Gateway 模型', key: 'gatewayModelName' },
  { title: '类型', key: 'modelType', width: 110, render: (row) => modelTypeLabel(row.modelType) },
  { title: '上游模型', key: 'upstreamModelName' },
  { title: '渠道 ID', key: 'channelId', width: 80 },
  { title: '租户 ID', key: 'tenantId', width: 80 },
  { title: '权重', key: 'weight', width: 70 },
  { title: 'Canary %', key: 'canaryPercent', width: 80 },
  {
    title: '状态',
    key: 'status',
    render: (row) => h(StatusTag, { status: row.status }),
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
    const result = await listModelMappings({
      gatewayModelName: filters.gatewayModelName || undefined,
      modelType: filters.modelType ?? undefined,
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
    tenantId: null,
    gatewayModelName: '',
    channelId: null,
    upstreamModelName: '',
    weight: 100,
    canaryPercent: 0,
    status: 'ENABLED',
  })
  showModal.value = true
}

function openEdit(row: ModelMappingResponse) {
  editing.value = row
  Object.assign(form, {
    tenantId: row.tenantId,
    gatewayModelName: row.gatewayModelName,
    channelId: row.channelId,
    upstreamModelName: row.upstreamModelName,
    weight: row.weight,
    canaryPercent: row.canaryPercent,
    status: row.status === 1 ? 'ENABLED' : 'DISABLED',
  })
  showModal.value = true
}

async function submitForm() {
  if (!form.channelId || !form.gatewayModelName || !form.upstreamModelName) {
    message.warning('请填写必填字段')
    return
  }
  try {
    const base = {
      tenantId: form.tenantId ?? undefined,
      gatewayModelName: form.gatewayModelName,
      channelId: form.channelId,
      upstreamModelName: form.upstreamModelName,
      weight: form.weight,
      canaryPercent: form.canaryPercent,
      status: form.status,
    }
    if (editing.value) {
      const data = await updateModelMapping(editing.value.id, base)
      setDebugData(data)
      message.success('更新成功')
    } else {
      const data = await createModelMapping(base)
      setDebugData(data)
      message.success('创建成功')
    }
    showModal.value = false
    await loadData()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '保存失败')
  }
}

function confirmDelete(row: ModelMappingResponse) {
  dialog.warning({
    title: '确认删除',
    content: `确定删除映射「${row.gatewayModelName}」？`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      await deleteModelMapping(row.id)
      message.success('已删除')
      await loadData()
    },
  })
}

onMounted(loadData)
</script>

<template>
  <div>
    <PageHeader title="模型映射">
      <template #actions>
        <n-button type="primary" @click="openCreate">新建映射</n-button>
      </template>
    </PageHeader>

    <n-space style="margin-bottom: 12px">
      <n-input v-model:value="filters.gatewayModelName" placeholder="Gateway 模型名" clearable style="width: 180px" />
      <n-select v-model:value="filters.modelType" :options="modelTypeOptions" placeholder="模型类型" clearable style="width: 160px" />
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

    <n-modal v-model:show="showModal" preset="card" :title="editing ? '编辑映射' : '新建映射'" style="width: 520px">
      <n-form :model="form" label-placement="left" label-width="120">
        <n-form-item label="租户"><TenantSelect v-model:value="form.tenantId" placeholder="留空为全局" /></n-form-item>
        <n-form-item label="Gateway 模型" required><n-input v-model:value="form.gatewayModelName" /></n-form-item>
        <n-form-item label="渠道" required><ChannelSelect v-model:value="form.channelId" :clearable="false" /></n-form-item>
        <n-form-item label="上游模型" required><n-input v-model:value="form.upstreamModelName" /></n-form-item>
        <n-form-item label="权重"><n-input-number v-model:value="form.weight" :min="1" style="width: 100%" /></n-form-item>
        <n-form-item label="Canary %"><n-input-number v-model:value="form.canaryPercent" :min="0" :max="100" style="width: 100%" /></n-form-item>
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
