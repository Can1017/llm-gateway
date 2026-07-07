<script setup lang="ts">
import {
  NLayout,
  NLayoutHeader,
  NLayoutSider,
  NLayoutContent,
  NMenu,
  NButton,
  NSpace,
  NTag,
} from 'naive-ui'
import { computed, ref } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import type { MenuOption } from 'naive-ui'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const collapsed = ref(false)

const menuOptions = computed<MenuOption[]>(() => {
  const items: MenuOption[] = [
    { label: '首页', key: '/home' },
  ]

  if (auth.isSuperAdmin) {
    items.push(
      { label: '租户', key: '/tenants' },
      { label: '渠道', key: '/channels' },
      { label: '模型映射', key: '/model-mappings' },
      { label: '能力模型', key: '/capability-models' },
      { label: '模型定价', key: '/model-prices' },
      { label: 'Admin 用户', key: '/admin-users' },
    )
  }

  if (auth.hasRole(['SUPER_ADMIN', 'TENANT_ADMIN'])) {
    items.push(
      { label: '用量统计', key: '/usage-stats' },
      { label: '缓存命中率', key: '/cache-hit-rate' },
      { label: '计费大盘', key: '/billing-summary' },
      { label: '请求日志', key: '/request-logs' },
      { label: '内部用户', key: '/users' },
      { label: '部门', key: '/departments' },
      { label: '限流策略', key: '/rate-limit-policies' },
      { label: '模型访问策略', key: '/model-access-policies' },
    )
  }

  return items
})

const activeKey = computed(() => {
  const path = route.path
  if (path.startsWith('/tenants/')) return '/tenants'
  if (path.startsWith('/channels/')) return '/channels'
  if (path.startsWith('/keys/')) return '/users'
  return path
})

function handleMenuSelect(key: string) {
  router.push(key)
}

function logout() {
  auth.logout()
  router.push('/login')
}
</script>

<template>
  <n-layout has-sider style="min-height: 100vh">
    <n-layout-sider
      bordered
      collapse-mode="width"
      :collapsed-width="64"
      :width="220"
      :collapsed="collapsed"
      show-trigger
      @collapse="collapsed = true"
      @expand="collapsed = false"
    >
      <div class="brand">ArkGateway Admin</div>
      <n-menu
        :value="activeKey"
        :collapsed="collapsed"
        :collapsed-width="64"
        :options="menuOptions"
        @update:value="handleMenuSelect"
      />
    </n-layout-sider>
    <n-layout>
      <n-layout-header bordered class="header">
        <span class="page-title">{{ route.meta.title ?? '控制台' }}</span>
        <n-space align="center">
          <n-tag size="small">{{ auth.user?.username }}</n-tag>
          <n-tag size="small" type="info">{{ auth.user?.role }}</n-tag>
          <n-button size="small" quaternary @click="logout">退出</n-button>
        </n-space>
      </n-layout-header>
      <n-layout-content content-style="padding: 20px">
        <RouterView />
      </n-layout-content>
    </n-layout>
  </n-layout>
</template>

<style scoped>
.brand {
  padding: 16px;
  font-weight: 700;
  font-size: 15px;
  border-bottom: 1px solid var(--n-border-color);
}

.header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 20px;
  height: 56px;
}

.page-title {
  font-weight: 600;
}
</style>
