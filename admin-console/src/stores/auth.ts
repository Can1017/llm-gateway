import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { login as loginApi } from '@/api/auth'
import {
  clearStoredUser,
  clearToken,
  getStoredUser,
  getToken,
  setStoredUser,
  setToken,
} from '@/api/client'
import type { AdminRole } from '@/types/api'
import type { LoginRequest, LoginResponse } from '@/types/entities'

export const useAuthStore = defineStore('auth', () => {
  const token = ref<string | null>(getToken())
  const user = ref<LoginResponse | null>(getStoredUser<LoginResponse>())

  const isLoggedIn = computed(() => !!token.value)
  const isSuperAdmin = computed(() => user.value?.role === 'SUPER_ADMIN')
  const tenantId = computed(() => user.value?.tenantId ?? null)

  let loginInFlight: Promise<LoginResponse> | null = null

  async function login(payload: LoginRequest) {
    if (loginInFlight) {
      return loginInFlight
    }
    loginInFlight = loginApi(payload).then((result) => {
      token.value = result.token
      user.value = result
      setToken(result.token)
      setStoredUser(result)
      return result
    }).finally(() => {
      loginInFlight = null
    })
    return loginInFlight
  }

  function logout() {
    token.value = null
    user.value = null
    clearToken()
    clearStoredUser()
  }

  function hasRole(roles: AdminRole[]): boolean {
    if (!user.value) return false
    return roles.includes(user.value.role)
  }

  return {
    token,
    user,
    isLoggedIn,
    isSuperAdmin,
    tenantId,
    login,
    logout,
    hasRole,
  }
})
