<script setup lang="ts">
import { NAlert, NButton, NInput, NModal, NSpace, useMessage } from 'naive-ui'

defineProps<{
  show: boolean
  title?: string
  plaintextKey: string
}>()

const emit = defineEmits<{
  'update:show': [value: boolean]
}>()

const message = useMessage()

async function copyKey(key: string) {
  await navigator.clipboard.writeText(key)
  message.success('已复制到剪贴板')
}

function close() {
  emit('update:show', false)
}
</script>

<template>
  <n-modal
    :show="show"
    preset="card"
    :title="title ?? '密钥（仅展示一次）'"
    style="width: 560px"
    :mask-closable="false"
    @update:show="emit('update:show', $event)"
  >
    <n-alert type="warning" title="请立即保存" style="margin-bottom: 12px">
      关闭后将无法再次查看完整密钥，仅能通过 keyPrefix 识别。
    </n-alert>
    <n-input :value="plaintextKey" readonly type="textarea" :rows="3" />
    <template #footer>
      <n-space justify="end">
        <n-button @click="copyKey(plaintextKey)">复制</n-button>
        <n-button type="primary" @click="close">我已保存</n-button>
      </n-space>
    </template>
  </n-modal>
</template>
