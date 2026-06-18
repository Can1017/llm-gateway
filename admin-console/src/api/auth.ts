import { postRaw } from './client'
import type { LoginRequest, LoginResponse } from '@/types/entities'

export function login(data: LoginRequest) {
  return postRaw<LoginResponse>('/admin/auth/login', data)
}
