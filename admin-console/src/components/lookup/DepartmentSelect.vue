<script setup lang="ts">
import { NSelect } from 'naive-ui'
import { ref, watch } from 'vue'
import { formatLookupLabel, lookupDepartments } from '@/api/lookups'
import { ENTITY_STATUS } from '@/utils/constants'

const modelValue = defineModel<number | null>('value', { default: null })

const props = withDefaults(
  defineProps<{
    tenantId?: number | null
    clearable?: boolean
    disabled?: boolean
    placeholder?: string
  }>(),
  {
    clearable: true,
    placeholder: '选择部门',
  },
)

const loading = ref(false)
const options = ref<{ label: string; value: number }[]>([])

async function load() {
  if (props.tenantId == null) {
    options.value = []
    modelValue.value = null
    return
  }
  loading.value = true
  try {
    const items = await lookupDepartments({
      tenantId: props.tenantId,
      status: ENTITY_STATUS.ENABLED,
      limit: 200,
    })
    options.value = items.map((item) => ({
      value: item.id,
      label: formatLookupLabel(item),
    }))
  } finally {
    loading.value = false
  }
}

watch(() => props.tenantId, load, { immediate: true })
</script>

<template>
  <n-select
    v-model:value="modelValue"
    :options="options"
    :loading="loading"
    :clearable="clearable"
    :disabled="disabled || tenantId == null"
    :placeholder="tenantId == null ? '请先选择租户' : placeholder"
    filterable
    style="width: 100%"
  />
</template>
