import { createRouter, createWebHistory } from 'vue-router'
import type { AdminRole } from '@/types/api'
import { useAuthStore } from '@/stores/auth'

declare module 'vue-router' {
  interface RouteMeta {
    roles?: AdminRole[]
    title?: string
    public?: boolean
  }
}

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { public: true, title: '登录' },
    },
    {
      path: '/',
      component: () => import('@/layouts/AppLayout.vue'),
      children: [
        { path: '', redirect: '/home' },
        {
          path: 'home',
          name: 'home',
          component: () => import('@/views/HomeView.vue'),
          meta: { title: '首页' },
        },
        {
          path: 'usage-stats',
          name: 'usage-stats',
          component: () => import('@/views/UsageStatsView.vue'),
          meta: { roles: ['SUPER_ADMIN', 'TENANT_ADMIN'], title: '用量统计' },
        },
        {
          path: 'cache-hit-rate',
          name: 'cache-hit-rate',
          component: () => import('@/views/CacheHitRateView.vue'),
          meta: { roles: ['SUPER_ADMIN', 'TENANT_ADMIN'], title: '缓存命中率' },
        },
        {
          path: 'request-logs',
          name: 'request-logs',
          component: () => import('@/views/RequestLogsView.vue'),
          meta: { roles: ['SUPER_ADMIN', 'TENANT_ADMIN'], title: '请求日志' },
        },
        {
          path: 'billing-summary',
          name: 'billing-summary',
          component: () => import('@/views/BillingSummaryView.vue'),
          meta: { roles: ['SUPER_ADMIN', 'TENANT_ADMIN'], title: '计费大盘' },
        },
        {
          path: 'tenants',
          name: 'tenants',
          component: () => import('@/views/TenantsView.vue'),
          meta: { roles: ['SUPER_ADMIN'], title: '租户' },
        },
        {
          path: 'tenants/:id',
          name: 'tenant-detail',
          component: () => import('@/views/TenantDetailView.vue'),
          meta: { roles: ['SUPER_ADMIN'], title: '租户详情' },
        },
        {
          path: 'users',
          name: 'users',
          component: () => import('@/views/UsersView.vue'),
          meta: { roles: ['SUPER_ADMIN', 'TENANT_ADMIN'], title: '内部用户' },
        },
        {
          path: 'departments',
          name: 'departments',
          component: () => import('@/views/DepartmentsView.vue'),
          meta: { roles: ['SUPER_ADMIN', 'TENANT_ADMIN'], title: '部门' },
        },
        {
          path: 'rate-limit-policies',
          name: 'rate-limit-policies',
          component: () => import('@/views/RateLimitPoliciesView.vue'),
          meta: { roles: ['SUPER_ADMIN', 'TENANT_ADMIN'], title: '限流策略' },
        },
        {
          path: 'model-access-policies',
          name: 'model-access-policies',
          component: () => import('@/views/ModelAccessPoliciesView.vue'),
          meta: { roles: ['SUPER_ADMIN', 'TENANT_ADMIN'], title: '模型访问策略' },
        },
        {
          path: 'channels',
          name: 'channels',
          component: () => import('@/views/ChannelsView.vue'),
          meta: { roles: ['SUPER_ADMIN'], title: '渠道' },
        },
        {
          path: 'channels/:id/keys',
          name: 'channel-keys',
          component: () => import('@/views/ChannelKeysView.vue'),
          meta: { roles: ['SUPER_ADMIN'], title: '渠道密钥' },
        },
        {
          path: 'model-mappings',
          name: 'model-mappings',
          component: () => import('@/views/ModelMappingsView.vue'),
          meta: { roles: ['SUPER_ADMIN'], title: '模型映射' },
        },
        {
          path: 'capability-models',
          name: 'capability-models',
          component: () => import('@/views/CapabilityModelsView.vue'),
          meta: { roles: ['SUPER_ADMIN'], title: '能力模型' },
        },
        {
          path: 'model-prices',
          name: 'model-prices',
          component: () => import('@/views/ModelPricesView.vue'),
          meta: { roles: ['SUPER_ADMIN'], title: '模型定价' },
        },
        {
          path: 'admin-users',
          name: 'admin-users',
          component: () => import('@/views/AdminUsersView.vue'),
          meta: { roles: ['SUPER_ADMIN'], title: 'Admin 用户' },
        },
        {
          path: 'keys/:id',
          name: 'api-key-detail',
          component: () => import('@/views/ApiKeyDetailView.vue'),
          meta: { roles: ['SUPER_ADMIN', 'TENANT_ADMIN'], title: 'API Key' },
        },
      ],
    },
  ],
})

router.beforeEach((to) => {
  const auth = useAuthStore()

  if (to.meta.public) {
    if (auth.isLoggedIn && to.name === 'login') {
      return auth.isSuperAdmin ? '/tenants' : '/users'
    }
    return true
  }

  if (!auth.isLoggedIn) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }

  const roles = to.meta.roles
  if (roles && !auth.hasRole(roles)) {
    return auth.isSuperAdmin ? '/tenants' : '/users'
  }

  return true
})

export default router
