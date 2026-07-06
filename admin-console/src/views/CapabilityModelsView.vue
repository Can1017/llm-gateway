<script setup lang="ts">
import {
  NButton,
  NCard,
  NDataTable,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NProgress,
  NSelect,
  NSpace,
  NTag,
  useDialog,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import { computed, h, onMounted, reactive, ref } from 'vue'
import {
  createCapabilityModel,
  disableCapabilityModel,
  getCapabilityModel,
  listCapabilityModels,
  updateCapabilityModel,
} from '@/api/capabilityModels'
import { listChannels } from '@/api/channels'
import JsonPanel from '@/components/JsonPanel.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useDebugPanel } from '@/composables/useDebugPanel'
import type {
  CapabilityModelResponse,
  CapabilityModelSummaryResponse,
  ChannelResponse,
} from '@/types/entities'
import { ENTITY_STATUS } from '@/utils/constants'

interface RouteFormRow {
  channelId: number | null
  upstreamModelName: string
  weight: number
}

const message = useMessage()
const dialog = useDialog()
const { setDebugData } = useDebugPanel()

const loading = ref(false)
const records = ref<CapabilityModelSummaryResponse[]>([])
const total = ref(0)
const channels = ref<ChannelResponse[]>([])
const showCreateModal = ref(false)
const showDetailModal = ref(false)
const detail = ref<CapabilityModelResponse | null>(null)
const detailLoading = ref(false)

const filters = reactive({
  gatewayModelName: '',
  tenantId: null as number | null,
  pageNo: 1,
  pageSize: 20,
})

const createForm = reactive({
  tenantId: null as number | null,
  gatewayModelName: '',
  routes: [
    { channelId: null, upstreamModelName: '', weight: 10 },
    { channelId: null, upstreamModelName: '', weight: 10 },
  ] as RouteFormRow[],
})

const editRoutes = ref<RouteFormRow[]>([])

const channelOptions = computed(() =>
  channels.value.map((c) => ({ label: `#${c.id} ${c.name}`, value: c.id })),
)

const columns: DataTableColumns<CapabilityModelSummaryResponse> = [
  { title: 'Gateway 模型', key: 'gatewayModelName' },
  { title: '租户 ID', key: 'tenantId', width: 90, render: (row) => row.tenantId ?? '全局' },
  { title: '路由数', key: 'routeCount', width: 80 },
  { title: '总权重', key: 'totalWeight', width: 90 },
  {
    title: '操作',
    key: 'actions',
    width: 200,
    render: (row) =>
      h(NSpace, null, {
        default: () => [
          h(NButton, { size: 'small', onClick: () => openDetail(row.gatewayModelName) }, { default: () => '详情/编辑' }),
          h(NButton, { size: 'small', type: 'error', onClick: () => confirmDisable(row) }, { default: () => '禁用' }),
        ],
      }),
  },
]

async function loadChannels() {
  const result = await listChannels({ status: ENTITY_STATUS.ENABLED, pageNo: 1, pageSize: 200 })
  channels.value = result.records
}

async function loadData() {
  loading.value = true
  try {
    const result = await listCapabilityModels({
      gatewayModelName: filters.gatewayModelName || undefined,
      tenantId: filters.tenantId ?? undefined,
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
  createForm.tenantId = null
  createForm.gatewayModelName = ''
  createForm.routes = [
    { channelId: null, upstreamModelName: '', weight: 10 },
    { channelId: null, upstreamModelName: '', weight: 10 },
  ]
  showCreateModal.value = true
}

function addCreateRoute() {
  createForm.routes.push({ channelId: null, upstreamModelName: '', weight: 10 })
}

function removeCreateRoute(index: number) {
  if (createForm.routes.length <= 2) {
    message.warning('能力模型至少需要 2 条渠道路由')
    return
  }
  createForm.routes.splice(index, 1)
}

function validateRoutes(routes: RouteFormRow[]): boolean {
  if (routes.length < 2) {
    message.warning('至少需要 2 条渠道路由')
    return false
  }
  const channelIds = new Set<number>()
  for (const route of routes) {
    if (!route.channelId || !route.upstreamModelName.trim() || !route.weight || route.weight <= 0) {
      message.warning('请完整填写每条路由的渠道、上游模型与权重')
      return false
    }
    if (channelIds.has(route.channelId)) {
      message.warning('同一渠道不能重复出现')
      return false
    }
    channelIds.add(route.channelId)
  }
  return true
}

async function submitCreate() {
  if (!createForm.gatewayModelName.trim()) {
    message.warning('请输入 Gateway 模型名')
    return
  }
  if (!validateRoutes(createForm.routes)) return

  try {
    const data = await createCapabilityModel({
      tenantId: createForm.tenantId ?? undefined,
      gatewayModelName: createForm.gatewayModelName.trim(),
      routes: createForm.routes.map((r) => ({
        channelId: r.channelId!,
        upstreamModelName: r.upstreamModelName.trim(),
        weight: r.weight,
      })),
    })
    setDebugData(data)
    message.success('能力模型已创建')
    showCreateModal.value = false
    await loadData()
    await openDetail(data.gatewayModelName)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '创建失败')
  }
}

async function openDetail(gatewayModelName: string) {
  detailLoading.value = true
  showDetailModal.value = true
  detail.value = null
  try {
    detail.value = await getCapabilityModel(gatewayModelName)
    editRoutes.value = detail.value.routes.map((r) => ({
      channelId: r.channelId,
      upstreamModelName: r.upstreamModelName,
      weight: r.weight,
    }))
    setDebugData(detail.value)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '加载详情失败')
    showDetailModal.value = false
  } finally {
    detailLoading.value = false
  }
}

function addEditRoute() {
  editRoutes.value.push({ channelId: null, upstreamModelName: '', weight: 10 })
}

function removeEditRoute(index: number) {
  if (editRoutes.value.length <= 2) {
    message.warning('能力模型至少需要 2 条渠道路由')
    return
  }
  editRoutes.value.splice(index, 1)
}

async function submitUpdate() {
  if (!detail.value) return
  if (!validateRoutes(editRoutes.value)) return

  try {
    const data = await updateCapabilityModel(detail.value.gatewayModelName, {
      routes: editRoutes.value.map((r) => ({
        channelId: r.channelId!,
        upstreamModelName: r.upstreamModelName.trim(),
        weight: r.weight,
      })),
    })
    detail.value = data
    editRoutes.value = data.routes.map((r) => ({
      channelId: r.channelId,
      upstreamModelName: r.upstreamModelName,
      weight: r.weight,
    }))
    setDebugData(data)
    message.success('已更新，哈希环分布已刷新')
    await loadData()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '更新失败')
  }
}

function confirmDisable(row: CapabilityModelSummaryResponse) {
  dialog.warning({
    title: '确认禁用',
    content: `禁用后 Gateway 将不再路由到能力模型「${row.gatewayModelName}」。`,
    positiveText: '禁用',
    negativeText: '取消',
    onPositiveClick: async () => {
      await disableCapabilityModel(row.gatewayModelName)
      message.success('已禁用')
      showDetailModal.value = false
      await loadData()
    },
  })
}

onMounted(async () => {
  await loadChannels()
  await loadData()
})
</script>

<template>
  <div>
    <PageHeader title="能力模型">
      <template #actions>
        <n-button type="primary" @click="openCreate">新建能力模型</n-button>
      </template>
    </PageHeader>

    <n-space style="margin-bottom: 12px">
      <n-input v-model:value="filters.gatewayModelName" placeholder="Gateway 模型名" clearable style="width: 200px" />
      <n-input-number v-model:value="filters.tenantId" placeholder="租户 ID" clearable style="width: 140px" />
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

    <n-modal v-model:show="showCreateModal" preset="card" title="新建能力模型" style="width: 640px">
      <n-form label-placement="left" label-width="120">
        <n-form-item label="Gateway 模型名" required>
          <n-input v-model:value="createForm.gatewayModelName" placeholder="如 text-budget" />
        </n-form-item>
        <n-form-item label="租户 ID">
          <n-input-number v-model:value="createForm.tenantId" :min="1" clearable style="width: 100%" placeholder="留空为全局" />
        </n-form-item>
        <n-form-item label="渠道路由" required>
          <n-space vertical style="width: 100%">
            <div v-for="(route, index) in createForm.routes" :key="index" class="route-row">
              <n-select
                v-model:value="route.channelId"
                :options="channelOptions"
                placeholder="渠道"
                style="width: 180px"
              />
              <n-input v-model:value="route.upstreamModelName" placeholder="上游模型名" style="flex: 1" />
              <n-input-number v-model:value="route.weight" :min="1" placeholder="权重" style="width: 100px" />
              <n-button quaternary type="error" @click="removeCreateRoute(index)">删</n-button>
            </div>
            <n-button dashed block @click="addCreateRoute">+ 添加渠道</n-button>
          </n-space>
        </n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showCreateModal = false">取消</n-button>
          <n-button type="primary" @click="submitCreate">创建</n-button>
        </n-space>
      </template>
    </n-modal>

    <n-modal
      v-model:show="showDetailModal"
      preset="card"
      :title="detail ? `能力模型：${detail.gatewayModelName}` : '能力模型详情'"
      style="width: 720px"
    >
      <div v-if="detailLoading" class="loading-hint">加载中...</div>
      <template v-else-if="detail">
        <n-card title="一致性哈希环分布" size="small" style="margin-bottom: 16px">
          <n-space vertical style="width: 100%">
            <div v-for="item in detail.hashRingDistribution" :key="item.channelId" class="ring-row">
              <div class="ring-label">
                <n-tag size="small">#{{ item.channelId }}</n-tag>
                {{ item.channelName ?? '未知渠道' }}
                <span class="ring-meta">权重 {{ item.weight }} · {{ item.vnodeCount }} vnodes</span>
              </div>
              <n-progress
                type="line"
                :percentage="Math.round(item.ringSharePercent * 10) / 10"
                :indicator-placement="'inside'"
              />
            </div>
          </n-space>
        </n-card>

        <n-form label-placement="left" label-width="100">
          <n-form-item label="编辑路由">
            <n-space vertical style="width: 100%">
              <div v-for="(route, index) in editRoutes" :key="index" class="route-row">
                <n-select
                  v-model:value="route.channelId"
                  :options="channelOptions"
                  placeholder="渠道"
                  style="width: 180px"
                />
                <n-input v-model:value="route.upstreamModelName" placeholder="上游模型名" style="flex: 1" />
                <n-input-number v-model:value="route.weight" :min="1" style="width: 100px" />
                <n-button quaternary type="error" @click="removeEditRoute(index)">删</n-button>
              </div>
              <n-button dashed block @click="addEditRoute">+ 添加渠道</n-button>
            </n-space>
          </n-form-item>
        </n-form>
      </template>
      <template #footer>
        <n-space justify="space-between" style="width: 100%">
          <n-button
            v-if="detail"
            type="error"
            @click="confirmDisable({ gatewayModelName: detail.gatewayModelName, tenantId: detail.tenantId, routeCount: detail.routes.length, totalWeight: 0 })"
          >
            禁用模型
          </n-button>
          <n-space>
            <n-button @click="showDetailModal = false">关闭</n-button>
            <n-button type="primary" :disabled="!detail" @click="submitUpdate">保存路由/权重</n-button>
          </n-space>
        </n-space>
      </template>
    </n-modal>

    <JsonPanel />
  </div>
</template>

<style scoped>
.route-row {
  display: flex;
  gap: 8px;
  align-items: center;
  width: 100%;
}

.ring-row {
  width: 100%;
}

.ring-label {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
  font-size: 13px;
}

.ring-meta {
  margin-left: auto;
  color: #888;
  font-size: 12px;
}

.loading-hint {
  padding: 24px;
  text-align: center;
  color: #888;
}
</style>
