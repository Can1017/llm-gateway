<script setup lang="ts">
import { NCollapse, NCollapseItem, NCode } from 'naive-ui'
import { computed } from 'vue'
import { useDebugPanel } from '@/composables/useDebugPanel'

const { lastResponse } = useDebugPanel()

const jsonText = computed(() => {
  if (lastResponse.value == null) return '暂无数据'
  return JSON.stringify(lastResponse.value, null, 2)
})
</script>

<template>
  <n-collapse>
    <n-collapse-item title="调试面板（最近 API 响应）" name="debug">
      <n-code :code="jsonText" language="json" word-wrap />
    </n-collapse-item>
  </n-collapse>
</template>
