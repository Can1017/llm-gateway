<script setup lang="ts">
import { NSelect } from 'naive-ui'
import { onMounted, ref } from 'vue'
import { formatLookupLabel, lookupChannels } from '@/api/lookups'
import { ENTITY_STATUS } from '@/utils/constants'

const modelValue = defineModel<number | null>('value', { default: null })

withDefaults(
  defineProps<{
    clearable?: boolean
    disabled?: boolean
    placeholder?: string
  }>(),
  {
    clearable: true,
    placeholder: '选择渠道',
  },
)

const loading = ref(false)
const options = ref<{ label: string; value: number }[]>([])

async function load() {
  loading.value = true
  try {
    const items = await lookupChannels({ status: ENTITY_STATUS.ENABLED, limit: 200 })
    options.value = items.map((item) => ({
      value: item.id,
      label: formatLookupLabel(item),
    }))
  } finally {
    loading.value = false
  }
}

onMounted(load)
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
