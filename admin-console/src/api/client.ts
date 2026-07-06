import axios, { type AxiosError, type AxiosResponse } from 'axios'
import type { ApiResponse } from '@/types/api'

const TOKEN_KEY = 'admin_token'
const USER_KEY = 'admin_user'

export const getToken = (): string | null => localStorage.getItem(TOKEN_KEY)
export const setToken = (token: string): void => localStorage.setItem(TOKEN_KEY, token)
export const clearToken = (): void => localStorage.removeItem(TOKEN_KEY)

export const getStoredUser = <T>(): T | null => {
  const raw = localStorage.getItem(USER_KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw) as T
  } catch {
    return null
  }
}

export const setStoredUser = (user: unknown): void => {
  localStorage.setItem(USER_KEY, JSON.stringify(user))
}

export const clearStoredUser = (): void => localStorage.removeItem(USER_KEY)

let onUnauthorized: (() => void) | null = null

export const setUnauthorizedHandler = (handler: () => void): void => {
  onUnauthorized = handler
}

const client = axios.create({
  baseURL: '/api',
  timeout: 30_000,
})

client.interceptors.request.use((config) => {
  const token = getToken()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

client.interceptors.response.use(
  (response: AxiosResponse<ApiResponse<unknown>>) => {
    const body = response.data
    if (!body.success) {
      return Promise.reject(new Error(body.message ?? 'request failed'))
    }
    response.data = body.data as ApiResponse<unknown>
    return response
  },
  (error: AxiosError<ApiResponse<unknown>>) => {
    const requestUrl = error.config?.url ?? ''
    if (error.response?.status === 401 && !requestUrl.includes('/admin/auth/login')) {
      onUnauthorized?.()
    }
    const message =
      error.response?.data?.message ?? error.message ?? 'network error'
    return Promise.reject(new Error(message))
  },
)

export default client

export async function getRaw<T>(url: string, params?: Record<string, unknown>): Promise<T> {
  const response = await client.get<T>(url, { params })
  return response.data
}

export async function postRaw<T>(url: string, data?: unknown): Promise<T> {
  const response = await client.post<T>(url, data)
  return response.data
}

export async function putRaw<T>(url: string, data?: unknown): Promise<T> {
  const response = await client.put<T>(url, data)
  return response.data
}

export async function deleteRaw<T>(url: string): Promise<T> {
  const response = await client.delete<T>(url)
  return response.data
}
