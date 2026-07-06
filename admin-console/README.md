# ArkGateway Admin Console

内部开发调试控制台，用于调用 Java Admin REST API、观察响应、验证控制面配置。

## 前置条件

1. 基础设施已启动：`docker compose up -d`（MySQL / Redis / Kafka）
2. Admin 后端已启动，默认端口 **8081**

```powershell
cd G:\ArkGateway\admin
mvn spring-boot:run
```

## 启动前端

```powershell
cd G:\ArkGateway\admin-console
npm install
npm run dev
```

浏览器访问 http://localhost:5173

Vite 会将 `/api` 代理到 `http://localhost:8081`，无需额外 CORS 配置。

## 默认账号

| 用户名 | 密码 | 角色 |
|--------|------|------|
| admin | password123 | SUPER_ADMIN |

（见 `docker/mysql/init.sql` 种子数据）

## 功能模块

| 模块 | 路径 | 角色 |
|------|------|------|
| 租户 | /tenants | SUPER_ADMIN |
| 内部用户 | /users | SUPER / TENANT |
| 部门 | /departments | SUPER / TENANT |
| 限流策略 | /rate-limit-policies | SUPER / TENANT |
| 模型访问策略 | /model-access-policies | SUPER / TENANT |
| 渠道 & 上游 Key | /channels | SUPER_ADMIN |
| 模型映射 | /model-mappings | SUPER_ADMIN |
| 模型定价 | /model-prices | SUPER_ADMIN |
| Admin 用户 | /admin-users | SUPER_ADMIN |
| API Key 详情/限流 | /keys/:id | SUPER / TENANT |

各页面底部有 **调试面板**，展示最近一次 API 响应 JSON。

## 构建

```powershell
npm run build
npm run preview
```

## 说明

- 本控制台 **不包含** Gateway SSE 推理测试；请使用仓库 `scripts/` 下的 curl 脚本。
- Gateway Key 明文仅在创建时展示一次，关闭后不可再查。
