<script setup lang="ts">
import { NCard, NGrid, NGridItem, NStatistic } from 'naive-ui'
import { useAuthStore } from '@/stores/auth'
import JsonPanel from '@/components/JsonPanel.vue'

const auth = useAuthStore()
</script>

<template>
  <div>
    <n-grid :cols="3" :x-gap="16">
      <n-grid-item>
        <n-card title="当前用户">
          <n-statistic label="用户名" :value="auth.user?.username ?? '-'" />
        </n-card>
      </n-grid-item>
      <n-grid-item>
        <n-card title="角色">
          <n-statistic label="Admin Role" :value="auth.user?.role ?? '-'" />
        </n-card>
      </n-grid-item>
      <n-grid-item>
        <n-card title="租户范围">
          <n-statistic
            label="tenantId"
            :value="auth.user?.tenantId != null ? String(auth.user.tenantId) : '全局'"
          />
        </n-card>
      </n-grid-item>
    </n-grid>
    <div style="margin-top: 16px">
      <n-card title="说明">
        <p>这是 ArkGateway 内部开发调试控制台，用于调用 Admin REST API 并观察响应。</p>
        <p>Gateway 推理测试请使用仓库 <code>scripts/</code> 下的 curl 脚本，不在此控制台范围内。</p>
      </n-card>
    </div>
    <div style="margin-top: 16px">
      <JsonPanel />
    </div>
  </div>
</template>

<style scoped>
p {
  margin: 0 0 8px;
  line-height: 1.6;
}
</style>
