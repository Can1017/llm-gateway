<script setup lang="ts">
import { NSelect } from 'naive-ui'
import { ref, watch } from 'vue'
import { formatLookupLabel, lookupApiKeys } from '@/api/lookups'

const modelValue = defineModel<number | null>('value', { default: null })

const props = withDefaults(
  defineProps<{
    tenantId: number
    clearable?: boolean
    disabled?: boolean
    placeholder?: string
  }>(),
  {
    clearable: true,
    placeholder: '选择 API Key',
  },
)

const loading = ref(false)
const options = ref<{ label: string; value: number }[]>([])

async function load() {
  loading.value = true
  try {
    const items = await lookupApiKeys({ tenantId: props.tenantId, limit: 200 })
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
    :disabled="disabled"
    :placeholder="placeholder"
    filterable
    style="width: 100%"
  />
</template>
