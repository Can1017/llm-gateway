---
name: admin-console
description: >-
  Builds and maintains the lightweight Vue dev console for ArkGateway Admin
  (Java control plane). Use when creating admin-console/, wiring Admin REST
  APIs, JWT auth, CRUD pages, or debugging control-plane endpoints. Not for
  Gateway SSE/chat UI or Billing plane work.
---

# ArkGateway Admin Console — Frontend Dev Skill

## Identity

ArkGateway 是纯后端项目；`admin-console/` 是 **内部开发调试控制台**，帮助开发人员调用 Admin REST、观察响应、验证配置下发效果。

**不是** 面向终端用户的 Chat UI，也 **不** 承载 Gateway SSE 推理（见 [ark-gateway/SKILL.md](../ark-gateway/SKILL.md) Out of Scope）。

| 归属 | 说明 |
|------|------|
| **本 skill** | `admin-console/` Vue 前端 |
| **ark-gateway skill** | Go Gateway、Java Admin/Billing 后端边界与热路径规则 |
| **Admin 后端** | `admin/` Spring Boot，默认 `:8081` |

实现非平凡功能前，先读 [ark-gateway/PROJECT_FINAL_PLAN.md](../../ark-gateway/PROJECT_FINAL_PLAN.md) 与 [docs/API_SCOPE.md](../../docs/API_SCOPE.md)。

## Tech Stack（轻量化默认）

| 层 | 选型 | 理由 |
|----|------|------|
| 框架 | **Vue 3** + Composition API + `<script setup>` | 轻量、上手快 |
| 构建 | **Vite** | 快速 HMR |
| 语言 | **TypeScript** | 与 Java DTO 字段对齐 |
| 路由 | **vue-router** | 按资源模块划分 |
| 状态 | **Pinia**（仅 auth + 全局 UI） | 避免过度抽象 |
| HTTP | **axios** | 统一拦截器 |
| UI | **Naive UI** 或 **Element Plus**（二选一，全项目统一） | 表格/表单/对话框够用即可 |
| 样式 | 组件库默认主题 + 少量 scoped CSS | 不做设计系统 |

**不要引入**：Nuxt、微前端、GraphQL、重型状态机、E2E 框架（除非用户明确要求）。

## Repository Layout

前端独立于 Java 模块，与 `admin/` 平级：

```text
admin-console/
├── index.html
├── package.json
├── vite.config.ts          # dev proxy → Admin :8081
├── tsconfig.json
├── src/
│   ├── main.ts
│   ├── App.vue
│   ├── api/                # 按后端 controller 分文件
│   │   ├── client.ts       # axios 实例 + 拦截器
│   │   ├── auth.ts
│   │   ├── tenants.ts
│   │   └── ...
│   ├── types/              # 与 Java record/DTO 镜像
│   │   ├── api.ts          # ApiResponse, PageResult
│   │   └── ...
│   ├── stores/auth.ts
│   ├── router/index.ts
│   ├── layouts/AppLayout.vue
│   ├── views/              # 一页一资源，CRUD 优先
│   └── components/         # 可复用：DataTable, JsonPanel, KeyRevealDialog
└── README.md               # 启动说明、默认账号
```

`.gitignore` 需包含 `node_modules/`、`dist/`。**不要**把构建产物提交进 `admin/src/main/resources/static/`（保持后端纯 API）。

## Local Dev

1. 基础设施 + Admin 后端已启动（见根目录 [README.md](../../README.md)）。
2. 前端 dev server 通过 **Vite proxy** 转发 `/api` → `http://localhost:8081`（Admin 当前 **无 CORS** 配置，禁止依赖浏览器直连跨域）。
3. 默认种子账号（`docker/mysql/init.sql`）：`admin` / `password123`（`SUPER_ADMIN`）。

`vite.config.ts` 代理示例：

```ts
export default defineConfig({
  server: {
    port: 5173,
    proxy: {
      '/api': { target: 'http://localhost:8081', changeOrigin: true },
    },
  },
});
```

## Backend Contract（必须遵守）

### 响应信封

```ts
interface ApiResponse<T> {
  success: boolean;
  data: T | null;
  message: string | null;
}
```

- `success === false` 时展示 `message`（Toast/Alert）。
- HTTP 4xx/5xx 同样解析 body 中的 `message`。

### 分页

```ts
interface PageResult<T> {
  total: number;
  pageNo: number;
  pageSize: number;
  records: T[];
}
```

列表页统一 query：`pageNo`（默认 1）、`pageSize`（默认 20），及各资源 filter 字段（见 [reference.md](reference.md)）。

### 鉴权

- 登录：`POST /api/admin/auth/login` → `{ token, adminUserId, username, role, tenantId }`
- 其余 `/api/**`：`Authorization: Bearer <token>`
- Token 存 `localStorage`（dev 控制台可接受；生产部署需另行评估）
- `401` / `session_expired` → 清 token、跳转登录

### 角色

| 角色 | 可见模块 |
|------|----------|
| `SUPER_ADMIN` | 全部（租户、渠道、模型映射/定价、Admin 用户等） |
| `TENANT_ADMIN` | 本租户：内部用户、部门、API Key、用户余额；租户余额充值仅 SUPER |

路由 `meta.roles` + 侧栏过滤；后端 `@RequireRole` 仍为准，前端只做 UX。

### 枚举与状态

- `EntityStatus`：`1` = ENABLED，`2` = DISABLED
- 表单/表格用标签展示，提交时传数字 code

## HTTP Client Pattern

`src/api/client.ts` 统一：

```ts
const client = axios.create({ baseURL: '/api', timeout: 30_000 });

client.interceptors.request.use((cfg) => {
  const token = localStorage.getItem('admin_token');
  if (token) cfg.headers.Authorization = `Bearer ${token}`;
  return cfg;
});

client.interceptors.response.use(
  (res) => {
    const body = res.data as ApiResponse<unknown>;
    if (!body.success) return Promise.reject(new Error(body.message ?? 'request failed'));
    return body.data;
  },
  (err) => {
    if (err.response?.status === 401) { /* logout + redirect */ }
    const msg = err.response?.data?.message ?? err.message;
    return Promise.reject(new Error(msg));
  },
);
```

每个 controller 对应一个 `api/*.ts`，导出 typed 函数，**不要在 view 里拼 URL**。

## Page Modules

按 Admin Controller 映射视图（完整路径与 DTO 见 [reference.md](reference.md)）：

| 视图 | API 前缀 | 角色 |
|------|----------|------|
| 登录 | `/api/admin/auth` | 公开 |
| 租户 | `/api/tenants` | SUPER |
| 租户余额 | `/api/tenants/{id}/balance` | 查：SUPER+TENANT；充：SUPER |
| Gateway API Key | `/api/tenants/{id}/keys`, `/api/keys/{id}` | SUPER+TENANT |
| 内部用户 | `/api/users` | SUPER+TENANT |
| 部门 | `/api/departments` | SUPER+TENANT |
| 用户余额 | `/api/users/{id}/balance` | SUPER+TENANT |
| 渠道 | `/api/channels` | SUPER |
| 渠道 Key | `/api/channels/{id}/keys` | SUPER |
| 模型映射 | `/api/model-mappings` | SUPER |
| 模型定价 | `/api/model-prices` | SUPER |
| Admin 用户 | `/api/admin/users` | SUPER |

### 每页最小能力（调试向）

1. **列表**：分页表格 + keyword/status 筛选（与后端 Query 对齐）
2. **创建/编辑**：对话框表单，字段与 Java `Create*Request` / `Update*Request` 一致
3. **详情**：抽屉或独立路由（可选）
4. **删除/禁用**：二次确认
5. **调试面板**：可选折叠 `JsonPanel`，展示最近一次 API 原始 `data`（方便观察结构）

### 特殊交互

| 场景 | UI 要求 |
|------|---------|
| 创建 Gateway Key | `CreateApiKeyResult.plaintextKey` **仅展示一次**；醒目复制 + 警告，关闭后不可再查 |
| 轮换渠道 Key | 同上，展示 rotate 返回的明文（若有） |
| 余额充值 | 数字输入 + 确认；成功后刷新余额 |
| 限流策略 | Key 详情页内嵌 `ratelimit` GET/PUT |
| 价格字段 | 四档 token 单价（cache hit/miss/write + completion），单位与后端一致（per 1M tokens） |

## Routing Sketch

```text
/login
/tenants                    [SUPER]
/tenants/:id                [SUPER]  # 详情 + 余额 + 下属 Key 入口
/users                      [SUPER, TENANT_ADMIN]
/departments                [SUPER, TENANT_ADMIN]
/channels                   [SUPER]
/channels/:id/keys          [SUPER]
/model-mappings             [SUPER]
/model-prices               [SUPER]
/admin-users                [SUPER]
/keys/:id                   [SUPER, TENANT_ADMIN]  # 限流、禁用
```

`TENANT_ADMIN` 登录后默认 landing：`/users` 或 `/keys`（本租户上下文）。

## Type Sync Workflow

新增或修改 Admin DTO 时：

1. 读 `admin/src/main/java/com/arkgateway/admin/dto/**` 对应 record
2. 更新 `admin-console/src/types/**`（字段名 camelCase 与 JSON 一致）
3. 更新 `api/*.ts` 与表单校验
4. 在 [reference.md](reference.md) 补充一行（若为新端点）

Java `LocalDateTime` JSON 通常为 ISO-8601 字符串；前端用 `string` 类型展示即可。

## Implementation Checklist

新功能或新页面：

```
- [ ] 确认归属 Admin 控制面（非 Gateway/Billing）
- [ ] 对照 Java Controller + DTO
- [ ] 添加 types + api 函数
- [ ] 列表/表单/角色守卫
- [ ] 错误与 loading 状态
- [ ] 本地 proxy 下手动点通 CRUD
- [ ] README 补充启动步骤（若变更）
```

## Anti-Patterns

| 禁止 | 原因 |
|------|------|
| 在 admin-console 做 Chat/SSE 对话页 | 违反项目边界；用 `scripts/` + curl 测 Gateway |
| 浏览器直连 `:8081` 不用 proxy | Admin 无 CORS，预检会失败 |
| 猜测 DTO 字段 | 与 Java validation 不一致导致 400 |
| 把 plaintext Key 存 localStorage | 安全风险 |
| 引入重型 admin 模板全家桶 | 违背轻量化目标 |
| 修改 Admin 后端仅为前端便利（除非必要） | 优先 adapter 层适配；CORS 仅在有明确部署需求时再加 |

## Verification

```powershell
cd admin-console
npm install
npm run dev
# 浏览器 http://localhost:5173 → 登录 → 租户列表 CRUD
npm run build   # 确保 TS 与打包通过
```

Gateway 推理验证 **不在本控制台范围**：

```powershell
# 见仓库 scripts/ 与 README
curl.exe -N -H "Authorization: Bearer <gateway-key>" ...
```

## Additional Reference

- Admin REST 端点、Query 参数、DTO 字段：[reference.md](reference.md)
- 后端架构与边界：[../ark-gateway/SKILL.md](../ark-gateway/SKILL.md)
