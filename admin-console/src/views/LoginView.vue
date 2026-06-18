<script setup lang="ts">
import {
  NButton,
  NCard,
  NForm,
  NFormItem,
  NInput,
  NSpace,
  useMessage,
} from 'naive-ui'
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()
const message = useMessage()
const loading = ref(false)

const form = reactive({
  username: 'admin',
  password: 'password123',
})

async function handleLogin() {
  loading.value = true
  try {
    const result = await auth.login(form)
    message.success(`欢迎，${result.username}`)
    const redirect = (route.query.redirect as string) || (result.role === 'SUPER_ADMIN' ? '/tenants' : '/users')
    router.push(redirect)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '登录失败')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <n-card title="ArkGateway Admin Console" style="width: 400px">
      <n-form :model="form" @submit.prevent="handleLogin">
        <n-form-item label="用户名">
          <n-input v-model:value="form.username" placeholder="admin" />
        </n-form-item>
        <n-form-item label="密码">
          <n-input
            v-model:value="form.password"
            type="password"
            show-password-on="click"
            @keyup.enter="handleLogin"
          />
        </n-form-item>
        <n-space justify="end">
          <n-button type="primary" :loading="loading" attr-type="submit" @click="handleLogin">
            登录
          </n-button>
        </n-space>
      </n-form>
      <p class="hint">本地默认账号：admin / password123</p>
    </n-card>
  </div>
</template>

<style scoped>
.login-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #f5f7fa;
}

.hint {
  margin: 16px 0 0;
  font-size: 12px;
  color: #888;
}
</style>
