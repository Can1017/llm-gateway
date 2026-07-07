<script setup lang="ts">
import { NSelect } from 'naive-ui'
import { computed, onMounted, ref } from 'vue'
import { formatLookupLabel, lookupTenants } from '@/api/lookups'
import { useAuthStore } from '@/stores/auth'
import { ENTITY_STATUS } from '@/utils/constants'

const modelValue = defineModel<number | null>('value', { default: null })

const props = withDefaults(
  defineProps<{
    clearable?: boolean
    disabled?: boolean
    placeholder?: string
  }>(),
  {
    clearable: true,
    placeholder: '选择租户',
  },
)

const auth = useAuthStore()
const loading = ref(false)
const options = ref<{ label: string; value: number }[]>([])

const selectDisabled = computed(
  () => props.disabled || (!auth.isSuperAdmin && options.value.length <= 1),
)

async function load() {
  loading.value = true
  try {
    const items = await lookupTenants({ status: ENTITY_STATUS.ENABLED, limit: 200 })
    options.value = items.map((item) => ({
      value: item.id,
      label: formatLookupLabel(item),
    }))
    if (!auth.isSuperAdmin && auth.tenantId != null && modelValue.value == null) {
      modelValue.value = auth.tenantId
    }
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
    :disabled="selectDisabled"
    :placeholder="placeholder"
    filterable
    style="width: 100%"
  />
</template>
