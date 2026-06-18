# Agent 集成方案：智能 Admin 助手 & 自愈运维

> 本文是 ArkGateway 的 Agent 集成规划，描述如何在完成 Alpha 闭环后，将 Agent 能力引入平台的运维面、管理面和自愈面。  
> 前置阅读：[PROJECT_FINAL_PLAN.md](./PROJECT_FINAL_PLAN.md)

---

## 1. 总体思路

Agent 从两个方向引入本项目，两者互补，共享同一套 MCP Tool 层：

| 方向 | 定位 | 交互模式 | 核心价值 |
|---|---|---|---|
| **路径一：智能 Admin 助手** | 对话式运维 + BI Agent | 管理员通过自然语言与 Agent 对话 | 降低运维门槛，让非技术人员也能操作和查询 |
| **路径二：自愈运维** | Agent 驱动的自动运维 | Agent 定时 / 事件驱动，自动执行决策 | 从被动响应升级为主动自愈，减少人工值守 |

两条路径的关系：

```text
                    管理员对话界面
                         │
            ┌────────────┼────────────┐
            ▼            ▼            ▼
      日常查询/BI    手动运维操作    告警确认
      (路径一主责)   (路径一主责)   (两条路径交汇)
            │            │            │
            └────────────┼────────────┘
                         │
               Admin MCP Server
               (统一 Tool 层)
                         │
            ┌────────────┼────────────┐
            ▼            ▼            ▼
       Java Admin    MySQL 直查   Redis 查询
            │
            ▼
    ┌──────────────────────────────┐
    │  路径二：自愈 Agent           │
    │  独立进程，定时/事件驱动      │
    │  采集监控数据 → 诊断 → 执行   │
    │  所有动作落 action_log        │
    └──────────────────────────────┘
```

**核心设计原则**：

1. **共用 Tool 层**：两条路径共享同一套 Admin MCP Server，区别仅在于调用方式——路径一是人在对话中触发，路径二是代码按规则自动触发
2. **分级自治**：自愈动作严格限定在 P0/P1（有明确工程判据的紧急场景），P2 事件走"诊断 → 建议 → 人工确认"的半自动流程
3. **可回滚**：所有自动动作都带 TTL，冷却期后自动恢复原状态
4. **可审计**：所有 Agent 动作落 `self_healing_action` 表，事后可复盘

---

## 2. 路径一：智能 Admin 助手

### 2.1 架构

```
管理员 ──自然语言──► Claude / 内部 LLM
                        │
                        │ MCP Protocol
                        ▼
              ┌─── Admin MCP Server ───┐
              │                        │
              │  ┌─ 运维 Tools ──────┐  │
              │  │ get_gateway_health │  │
              │  │ list_active_keys   │  │
              │  │ get_failover_stats │  │
              │  │ get_circuit_state  │  │
              │  │ get_rate_limit_hits│  │
              │  │ disable_key        │  │
              │  │ adjust_weight      │  │
              │  │ top_up_balance     │  │
              │  │ manage_api_key     │  │
              │  └────────────────────┘  │
              │                        │
              │  ┌─ BI Tools ─────────┐  │
              │  │ query_cost_by_dept │  │
              │  │ query_cost_by_model│  │
              │  │ query_cost_by_user │  │
              │  │ query_usage_trend  │  │
              │  │ query_budget_alert │  │
              │  │ export_bill_csv    │  │
              │  └────────────────────┘  │
              └──────────┬───────────────┘
                         │
              ┌──────────┼──────────┐
              ▼          ▼          ▼
         Java Admin   MySQL     Redis
         REST API    直查      直查
```

Admin MCP Server 是一个独立的轻量服务（建议用 Go 或 Node.js 实现，与 Gateway 同机部署），将 Java Admin 的 REST API 和数据库/Redis 的只读查询封装为 MCP Tools。

### 2.2 MCP Tool 设计

#### 2.2.1 运维类 Tools

**`get_gateway_overview`** — 网关运行概览

获取网关整体运行状态快照：总请求量、成功率、P99 延迟、活跃 Key 数、各渠道状态。

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `time_range_minutes` | integer | 15 | 统计窗口（分钟） |

返回：`total_requests`、`success_rate`、`p99_ttfb_ms`、`p99_duration_ms`、`active_key_count`、`channels[]`（含 status、error_rate、avg_ttfb_ms）、`failover_count`、`rate_limit_rejections`

---

**`detect_anomalies`** — 异常检测

扫描最近一段时间的异常模式：错误率突增、延迟飙升、余额预警、限流频繁的 Key。

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `time_range_hours` | integer | 1 | 扫描窗口（小时） |
| `sensitivity` | string | `medium` | 灵敏度：`low` / `medium` / `high` |

返回异常列表，每条含：`type`（ERROR_RATE_SPIKE / BALANCE_LOW / RATE_LIMIT_FREQUENT / LATENCY_SPIKE / KAFKA_LAG）、`severity`、`detail`、`suggested_action`

---

**`manage_api_key`** — API Key 管理

管理 Gateway API Key：创建、禁用、启用、吊销、调整额度、查询使用情况。

| 参数 | 类型 | 说明 |
|------|------|------|
| `action` | string | `create` / `disable` / `enable` / `revoke` / `adjust_quota` / `get_usage` |
| `tenant_code` | string | 租户编码 |
| `username` | string | 绑定用户（创建时） |
| `key_name` | string | Key 用途描述 |
| `rpm_limit` | integer | RPM 限制 |
| `tpm_limit` | integer | TPM 限制 |
| `daily_token_limit` | integer | 日 token 限额 |

创建 Key 时返回完整明文 Key（仅此一次），禁用/吊销操作自动触发 Redis Pub/Sub 通知 Gateway 刷新缓存。

---

**`adjust_channel_weight`** — 调整渠道权重

动态调整上游渠道的路由权重。

| 参数 | 类型 | 说明 |
|------|------|------|
| `channel_id` | integer | 渠道 ID |
| `new_weight` | integer | 新权重值 |
| `reason` | string | 调整原因（记录审计） |
| `ttl_seconds` | integer | 若无则为永久，有则到期自动恢复原权重 |

实现路径：Admin API → MySQL → Redis Pub/Sub → Gateway 即时生效。

---

**`force_circuit_state`** — 强制熔断状态

手动设置或覆盖渠道熔断状态。

| 参数 | 类型 | 说明 |
|------|------|------|
| `channel_id` | integer | 渠道 ID |
| `state` | string | `CLOSED` / `OPEN` / `HALF_OPEN` |
| `reason` | string | 操作原因 |
| `cooldown_seconds` | integer | 冷却时间（秒），到期自动恢复 HALF_OPEN |

---

#### 2.2.2 BI 类 Tools

**`query_cost_breakdown`** — 多维度成本拆解

按指定维度拆解模型调用成本，支持多维度交叉分析。

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `group_by` | string[] | — | 维度：`tenant` / `department` / `user` / `model` / `channel` / `date` / `hour` |
| `time_range` | string | `this_month` | `today` / `yesterday` / `this_week` / `this_month` / `last_month` / `custom` |
| `time_start` | string | — | 自定义起始（`time_range=custom` 时必填） |
| `time_end` | string | — | 自定义结束（`time_range=custom` 时必填） |
| `top_n` | integer | 10 | 返回 Top N 条 |
| `sort_by` | string | `cost` | 排序字段：`cost` / `tokens` / `requests` |

返回：`summary`（total_cost_cny、total_tokens、total_requests）+ `breakdown[]`（含各维度 cost_cny、tokens、requests、pct）

---

**`query_usage_trend`** — 使用趋势分析

查询指定时间段内的用量和费用趋势，支持同比和环比。

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `dimension` | string | `overall` | `tenant` / `department` / `user` / `model` / `channel` / `overall` |
| `entity_id` | integer | — | 维度实体 ID |
| `granularity` | string | `daily` | `hourly` / `daily` / `weekly` / `monthly` |
| `time_range_days` | integer | 30 | 时间跨度（天） |
| `compare_with` | string | `previous_period` | `previous_period` / `same_period_last_month` |

返回：`trend[]`（逐时间点 cost_cny、tokens、requests）、`change_pct`、`projected_monthly_cost_cny`

---

**`query_budget_status`** — 预算预警

查询各部门/租户的预算消耗状态，标识超支风险。

| 参数 | 类型 | 说明 |
|------|------|------|
| `tenant_id` | integer | 租户 ID |
| `month` | string | 月份（`YYYY-MM`） |

返回每部门：`monthly_budget_cny`、`spent_cny`、`spent_pct`、`status`（NORMAL / WARNING / OVERSPENT）、`projected_overspend_date`、`top_cost_model`

> **注意**：`monthly_budget` 字段在当前 `department` 表中不存在，需要在 Admin 侧新增预算配置能力。Alpha 阶段可在 MCP Server 内硬编码或从配置文件读取。

---

**`export_bill_csv`** — 账单导出

导出指定租户、指定时间段的完整账单报表。

| 参数 | 类型 | 说明 |
|------|------|------|
| `tenant_id` | integer | 租户 ID |
| `time_start` | string | 起始日期 |
| `time_end` | string | 结束日期 |

返回：CSV 文件路径及摘要（total_cost、按部门和模型的分项汇总）

---

### 2.3 典型对话场景

```
场景 A：日常巡检

管理员：这周网关运行情况怎么样？
Agent：  [调用 get_gateway_overview + detect_anomalies]
        本周总请求 89,203 次，成功率 99.3%。P99 延迟 1.1s。
        百炼和 DeepSeek 渠道均健康，未触发熔断。
        发生 4 次 failover，均在百炼首包超时后成功切换。
        有 3 个 Key 近 24 小时频繁触发限流，建议关注。

场景 B：成本归因

管理员：研发部这个月花了多少？按模型拆。
Agent：  [调用 query_cost_breakdown]
        研发部 6 月至今 ¥1,247.53：
          • gpt-4（经百炼 → qwen-max）: ¥782.30 (62.7%)
          • deepseek-chat: ¥465.23 (37.3%)
        较上月同期增长 18%，增量主要来自 gpt-4。

场景 C：异常调查与处置

管理员：平台工程部有个 Key 最近有点异常，帮我看看。
Agent：  [调用 query_cost_breakdown → query_usage_trend]
        平台工程部 "落曦的内部工具"（sk-demo...）6 月已花费
        ¥203.40，较 5 月全月 ¥45.10 大幅增长。近 7 天日均 600+
        次调用，推测为自动化测试任务。
        建议：与使用者确认，并设置日额度上限。

管理员：给这个 Key 设置日限额 5000 token。
Agent：  [调用 manage_api_key action=adjust_quota]
        已设置。建议通知 Key 负责人 platform-tools@example.com。
```

---

## 3. 路径二：Agent 驱动的自愈运维

### 3.1 架构

```
                  ┌─── Observability Pipeline ───┐
                  │                               │
    request_log ──┤                               ├──► 规则引擎
    failover_event┤ 定时轮询 MySQL / Redis          │    (确定性动作，无需 LLM)
    billing_ledger┤                               │
    Redis metrics─┤                               ├──► 诊断 Agent
                  │                               │    (需要推理的动作，调用 LLM)
                  └───────────────────────────────┘
                                     │
                                     ▼
                          ┌── Decision Engine ──┐
                          │                     │
                          │ 1. 异常检测触发器    │
                          │ 2. 严重度分级        │
                          │ 3. 动作门控          │
                          │ 4. 执行与自动回滚    │
                          └──────────┬──────────┘
                                     │
                         ┌───────────┼───────────┐
                         ▼           ▼           ▼
                   调整渠道权重   Key 紧急限速   发送告警
                   Redis Pub    Admin API    Webhook /
                   /Sub 通知    调用          IM / 邮件
```

自愈 Agent 是一个独立后台进程（建议用 Go 实现，与 Gateway 同机部署），按固定周期（默认 60 秒）轮询监控数据，或由 Kafka 指标 Topic 驱动（生产化阶段）。

### 3.2 动作分级矩阵

自愈运维的关键不是"什么都自动做"，而是建立正确的分级机制：

| 严重度 | 触发条件（示例） | Agent 行为 | 是否需要确认 |
|---|---|---|---|
| **P0** | 所有渠道全部 OPEN，无可用上游 | 立即切换至预设的静态 Fallback 端点；全员通知 | 事后通知 |
| **P1** | 主渠道连续错误率 > 30%，failover 次数 5min 内 > 10 | 自动将该渠道权重降至 0，流量切备用 | 执行同时通知 |
| **P2** | 某渠道 P99 TTFB 超过基线 3 倍 | 降低权重 50%，触发诊断 Agent 分析根因，生成建议 | 建议后管理员确认执行 |
| **P3** | 某 Key 用量异常增长 / 余额耗尽预警 | 自动限速 + 通知 Key 负责人 | 仅通知，不主动阻断 |
| **INFO** | 日报 / 周报，新异常模式发现 | 生成自然语言报告，推送至 IM | 不需要 |

### 3.3 规则引擎 Pipeline（确定性动作，不走 LLM）

以下规则由规则引擎直接执行，不消耗 LLM 调用：

```
每隔 60 秒：
    采集快照（request_log 统计、failover_event 最近记录、Redis 限流命中率、Kafka lag）

    [R1] 渠道错误率 > 30% 且 failover > 10次/5min        → P1 → 自动降权至 0
    [R2] 所有渠道 circuit_state = OPEN                    → P0 → 切换至静态 Fallback
    [R3] 某 Key 用量环比增长 > 500%（短窗口）             → P3 → 紧急限速 + 通知
    [R4] 余额 < 预估 24 小时消耗                           → P3 → 通知管理员
    [R5] Kafka lag > 10000                                → P2 → 触发诊断 Agent
    [R6] Redis 连接失败率 > 5%                             → P1 → 告警（无法自动修复）
    [R7] 某模型单位成本异常（实际/基准 > 1.5）             → P2 → 触发诊断 Agent
    [R8] failover_event 某渠道 failover_success=0 连续 N 次 → P1 → 自动 OPEN 熔断
```

### 3.4 诊断 Agent（需要 LLM 推理的复杂场景）

当规则引擎命中 P2 事件时，调用诊断 Agent 进行多维关联分析：

**`diagnose_incident`** — 根因诊断

| 参数 | 类型 | 说明 |
|------|------|------|
| `incident_time` | string | 异常发生时间 |
| `affected_channel_ids` | integer[] | 受影响渠道 |
| `lookback_minutes` | integer | 回溯窗口（默认 30） |

Agent 采集以下数据做交叉分析：

- `request_log` 中该渠道错误率、TTFB 时序
- `failover_event` 中关联的降级事件
- `channel` 表中近期配置变更
- 上游健康探针的延迟变化
- 同时间其他渠道是否有类似异常（区分上游问题 vs Gateway 自身问题）

返回：`primary_cause`（推断根因）、`confidence`（置信度 0-1）、`evidence[]`（证据链）、`timeline`（事件时间线）、`suggested_actions[]`（建议动作）

### 3.5 自动回滚机制

所有自动执行的变更均设 TTL，到期自动回滚：

```text
动作: adjust_channel_weight(channel=1, new_weight=0, ttl=300s)
  │
  ▼ (300秒后)
回滚: adjust_channel_weight(channel=1, new_weight=原值, reason="TTL到期自动恢复")
  │
  ▼
如果 24h 内同一渠道再次触发 → 延长 TTL + 通知人工介入
```

### 3.6 事后复盘

```
每日 09:00 自动生成《自愈运维日报》：
  • 过去 24h 触发异常检测次数
  • 自动执行动作列表（类型、目标、是否回滚）
  • 人工确认动作列表
  • 误报分析（标记为 FALSE_POSITIVE 的事件）
  • 建议优化的阈值

每周一 09:00 自动生成《自愈运维周报》：
  • 本周自动动作准确率
  • 各渠道可用性统计
  • 成本异常事件回顾
  • 建议调整的规则阈值
```

---

## 4. 新增数据表

以下两张表为 Agent 集成所需，建议在 Admin 模块的 DDL 迁移中新增。

### 4.1 `incident` — 异常事件表

```sql
CREATE TABLE IF NOT EXISTS `incident` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `incident_id` VARCHAR(64) NOT NULL COMMENT 'UUID',
  `severity` VARCHAR(8) NOT NULL COMMENT 'P0 / P1 / P2 / P3',
  `status` VARCHAR(16) NOT NULL DEFAULT 'OPEN' COMMENT 'OPEN / ACKNOWLEDGED / RESOLVED / FALSE_POSITIVE',
  `title` VARCHAR(256) NOT NULL COMMENT 'Human-readable summary',
  `trigger_rule` VARCHAR(64) COMMENT '命中规则编号 R1-R8',
  `affected_entities` JSON COMMENT '受影响的实体：{channel_ids, api_key_ids, tenant_ids}',
  `snapshot_data` JSON COMMENT '触发时的监控快照',
  `diagnosis` JSON COMMENT 'diagnose_incident 返回的诊断结果',
  `resolved_by` VARCHAR(32) DEFAULT NULL COMMENT 'AUTO / ADMIN / <username>',
  `resolved_at` DATETIME(3) DEFAULT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_incident_id` (`incident_id`),
  KEY `idx_incident_severity_status` (`severity`, `status`, `created_at`),
  KEY `idx_incident_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Incident tracking for self-healing agent';
```

### 4.2 `self_healing_action` — 自愈动作记录表

```sql
CREATE TABLE IF NOT EXISTS `self_healing_action` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `incident_id` VARCHAR(64) NOT NULL COMMENT '关联 incident.incident_id',
  `action_type` VARCHAR(32) NOT NULL COMMENT 'ADJUST_WEIGHT / FORCE_CIRCUIT / EMERGENCY_THROTTLE / DISABLE_KEY / TOP_UP / NOTIFY',
  `target_type` VARCHAR(32) NOT NULL COMMENT 'CHANNEL / API_KEY / TENANT / NONE',
  `target_id` BIGINT DEFAULT NULL COMMENT '目标实体 ID',
  `action_detail` JSON NOT NULL COMMENT '变更详情：{before, after, reason}',
  `severity` VARCHAR(8) NOT NULL COMMENT 'P0 / P1 / P2 / P3',
  `executed_by` VARCHAR(32) NOT NULL DEFAULT 'AUTO' COMMENT 'AUTO / ADMIN_CONFIRMED / MANUAL',
  `result` VARCHAR(16) DEFAULT NULL COMMENT 'SUCCESS / FAILED / ROLLED_BACK',
  `ttl_seconds` INT DEFAULT NULL COMMENT '自动回滚 TTL',
  `rolled_back_at` DATETIME(3) DEFAULT NULL COMMENT '回滚时间',
  `error_message` VARCHAR(1024) DEFAULT NULL COMMENT '执行失败原因',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_sha_incident` (`incident_id`),
  KEY `idx_sha_created` (`created_at`),
  KEY `idx_sha_type_result` (`action_type`, `result`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Self-healing agent action audit log';
```

---

## 5. 实现路线图

### Phase A：基础准备（Alpha 完成后，预计 3-5 天）

```
□ Admin MCP Server 框架搭建（Go / Node.js）
   - 选择 MCP SDK，搭建基础 server 骨架
   - 实现 3-5 个只读 Tool 验证链路（get_gateway_overview, query_cost_breakdown）
   - 配置 Claude Desktop 接入点

□ Java Admin 补全查询接口
   - 补充 request_log 聚合查询 API
   - 补充 billing_ledger 统计查询 API
   - 补充 failover_event 查询 API
   - 暴露 channel / key / tenant 的管理端点（如未完整）

□ 新增 incident + self_healing_action 表 DDL
   - 写入 init.sql 或独立迁移脚本
```

### Phase B：智能 Admin 助手（Phase A 后，预计 5-7 天）

```
□ 运维类 Tools 完整实现
   - get_gateway_overview
   - detect_anomalies
   - manage_api_key
   - adjust_channel_weight
   - force_circuit_state

□ BI 类 Tools 完整实现
   - query_cost_breakdown（多维度交叉分析）
   - query_usage_trend（趋势 + 环比）
   - query_budget_status（预算预警）
   - export_bill_csv

□ 自然语言 → Tool 调用的 Prompt 调优
   - 编写 Admin Assistant 的 Skill 定义
   - 调试典型对话场景的 Tool 选择准确率
   - 补充查询结果的自然语言润色规则
```

### Phase C：自愈运维（Phase B 后，预计 7-10 天）

```
□ 规则引擎实现
   - 监控数据采集层（定时轮询 MySQL/Redis）
   - R1-R8 规则编码
   - 严重度分级与动作门控

□ 诊断 Agent 实现
   - diagnose_incident Tool（多维交叉分析）
   - 证据链构建逻辑
   - 建议动作生成

□ 自动执行 + 回滚
   - adjust_channel_weight（带 TTL）
   - force_circuit_state（带 cooldown）
   - emergency_throttle（带 auto_revert）
   - 自动回滚调度器

□ 通知通道
   - Webhook 接入（钉钉 / 飞书 / 企业微信 / Slack）
   - 邮件通知（通过 Admin 已有 SMTP 能力）

□ 日报 / 周报生成
   - 自愈动作统计
   - 准确率与误报分析
   - 阈值优化建议
```

### Phase D：持续优化（长期）

```
□ 从定时轮询升级为 Kafka 指标 Topic 驱动（降低检测延迟）
□ 基于历史 incident 数据调优检测阈值（减少误报）
□ P1 动作逐步从"执行同时通知"过渡到受信任的完全自动执行
□ 引入 AB 测试框架验证阈值调整效果
□ Agent 行为 Dashboard（可视化的自愈动作 Timeline）
```

---

## 6. 关键设计决策

### 6.1 为什么规则引擎和诊断 Agent 要分开

规则引擎处理的是**确定性判据**（错误率 > 阈值、连续失败 N 次），不需要 LLM 推理，直接执行。诊断 Agent 处理的是**需要推理的模糊场景**（根因是什么、为什么成本异常、该建议什么动作）。

分开的好处：

- P0/P1 动作零 LLM 延迟，规则引擎在 1 秒内完成决策
- 只有 P2 复杂诊断才调用 LLM，控制成本
- 规则引擎即使 LLM 不可用也能独立运行

### 6.2 为什么 Admin MCP Server 是独立服务而不是嵌入 Java Admin

- Admin MCP Server 需要对 MySQL/Redis 做只读查询，有些聚合查询走直连比走 REST API 效率更高
- Go 实现的 MCP Server 可以与 Gateway 共享部署和运维体系
- 避免在 Java Admin 中引入 MCP 协议依赖，保持 Admin 职责单一
- MCP Server 是无状态的，便于横向扩展

### 6.3 为什么不一开始就完全自动化

- Alpha 阶段的监控数据量和异常模式积累不足，阈值需要基于真实运行数据调优
- 自动动作如果误触发（如上游临时抖动被误判为不可用），可能造成不必要的流量切换
- 先通过路径一让管理员看到 Agent 的判断和建议质量，建立信任后逐步下放自动执行权限

### 6.4 关于预算功能的前置依赖

`query_budget_status` Tool 需要部门级别的预算配置数据。当前 `department` 表没有 `monthly_budget` 字段。建议在 Admin Phase 中补充该字段，或在 MCP Server 初始阶段从配置文件读取静态预算映射，待 Admin 成熟后再迁移到数据库管理。

---

## 7. 参考

- [PROJECT_FINAL_PLAN.md](./PROJECT_FINAL_PLAN.md) — 15 天 Alpha 计划与总体架构
- [SKILL.md](./SKILL.md) — 编码规范与热路径约束
- [reference.md](./reference.md) — 实体清单与技术栈速查表
