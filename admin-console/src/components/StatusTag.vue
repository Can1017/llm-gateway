<script setup lang="ts">
import { NTag } from 'naive-ui'
import { statusLabel } from '@/utils/constants'
import { ENTITY_STATUS } from '@/utils/constants'

defineProps<{
  status: number
}>()
</script>

<template>
  <n-tag :type="status === ENTITY_STATUS.ENABLED ? 'success' : 'default'" size="small">
    {{ statusLabel(status) }}
  </n-tag>
</template>
