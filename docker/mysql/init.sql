-- ==========================================================
-- Ark Gateway - MySQL initialization
-- Source of truth: ark-gateway/PROJECT_FINAL_PLAN.md
--
-- Notes:
-- 1. Gateway API keys store key_hash only; plaintext is never persisted.
-- 2. Upstream provider keys are represented by encrypted/ciphertext placeholders.
-- 3. Billing and audit tables support the Alpha async billing and SSE failover flow.
-- ==========================================================

CREATE DATABASE IF NOT EXISTS `ark_gateway`
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

USE `ark_gateway`;

SET NAMES utf8mb4;
SET time_zone = '+00:00';

-- ----------------------------------------------------------
-- 1. Tenant / organization
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `tenant` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `code` VARCHAR(64) NOT NULL COMMENT 'Stable tenant code used by admin and reports',
  `name` VARCHAR(128) NOT NULL COMMENT 'Tenant / organization name',
  `contact_email` VARCHAR(128) DEFAULT NULL COMMENT 'Contact email',
  `manager` VARCHAR(64) DEFAULT NULL COMMENT 'Business owner',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `is_deleted` TINYINT NOT NULL DEFAULT 0 COMMENT '0-active, 1-deleted',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tenant_code` (`code`),
  KEY `idx_tenant_status` (`status`, `is_deleted`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Enterprise tenant / organization';

-- ----------------------------------------------------------
-- 2. Department, optional but useful for cost attribution
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `department` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `tenant_id` BIGINT NOT NULL COMMENT 'Tenant id',
  `parent_id` BIGINT DEFAULT NULL COMMENT 'Parent department id',
  `code` VARCHAR(64) NOT NULL COMMENT 'Department code within tenant',
  `name` VARCHAR(128) NOT NULL COMMENT 'Department name',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `is_deleted` TINYINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_department_tenant_code` (`tenant_id`, `code`),
  KEY `idx_department_tenant` (`tenant_id`, `status`, `is_deleted`),
  KEY `idx_department_parent` (`parent_id`),
  CONSTRAINT `fk_department_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenant` (`id`),
  CONSTRAINT `fk_department_parent` FOREIGN KEY (`parent_id`) REFERENCES `department` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Tenant department for quota and cost attribution';

-- ----------------------------------------------------------
-- 3. Internal employee / application account
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `user` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `tenant_id` BIGINT NOT NULL COMMENT 'Tenant id',
  `department_id` BIGINT DEFAULT NULL COMMENT 'Department id',
  `username` VARCHAR(64) NOT NULL COMMENT 'Login name / employee id / app name',
  `display_name` VARCHAR(128) DEFAULT NULL COMMENT 'Display name',
  `email` VARCHAR(128) DEFAULT NULL COMMENT 'Email',
  `user_type` VARCHAR(32) NOT NULL DEFAULT 'EMPLOYEE' COMMENT 'EMPLOYEE, APPLICATION',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `is_deleted` TINYINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_tenant_username` (`tenant_id`, `username`),
  KEY `idx_user_tenant_department` (`tenant_id`, `department_id`),
  KEY `idx_user_email` (`email`),
  CONSTRAINT `fk_user_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenant` (`id`),
  CONSTRAINT `fk_user_department` FOREIGN KEY (`department_id`) REFERENCES `department` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Internal employee or application account';

-- ----------------------------------------------------------
-- 4. Admin control-plane users
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `admin_user` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `username` VARCHAR(64) NOT NULL COMMENT 'Admin login name',
  `password_hash` VARCHAR(128) NOT NULL COMMENT 'BCrypt or stronger password hash',
  `role` VARCHAR(32) NOT NULL DEFAULT 'TENANT_ADMIN' COMMENT 'SUPER_ADMIN, TENANT_ADMIN',
  `tenant_id` BIGINT DEFAULT NULL COMMENT 'Null for SUPER_ADMIN; tenant scope for TENANT_ADMIN',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled',
  `last_login_at` DATETIME(3) DEFAULT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `is_deleted` TINYINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_admin_user_username` (`username`),
  KEY `idx_admin_user_tenant` (`tenant_id`, `status`),
  CONSTRAINT `fk_admin_user_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenant` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Java Control Admin user';

-- ----------------------------------------------------------
-- 5. Gateway API keys
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `api_key` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `tenant_id` BIGINT NOT NULL COMMENT 'Tenant id',
  `department_id` BIGINT DEFAULT NULL COMMENT 'Department id for attribution',
  `user_id` BIGINT DEFAULT NULL COMMENT 'Employee / application owner',
  `billing_scope` VARCHAR(16) NOT NULL DEFAULT 'TENANT' COMMENT 'TENANT or USER; decides which balance pool to deduct from',
  `name` VARCHAR(128) NOT NULL COMMENT 'Key purpose',
  `key_prefix` VARCHAR(32) NOT NULL COMMENT 'Safe display prefix only',
  `key_hash` CHAR(64) NOT NULL COMMENT 'SHA-256 hex of Gateway API key; plaintext is never stored',
  `allowed_models` JSON DEFAULT NULL COMMENT 'Optional model allowlist; null means policy default',
  `model_access_tier` VARCHAR(32) NOT NULL DEFAULT 'CAPABILITY_ONLY' COMMENT 'NAMED_AND_CAPABILITY or CAPABILITY_ONLY',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled, 3-revoked',
  `expires_at` DATETIME(3) DEFAULT NULL COMMENT 'Optional key expiration time',
  `last_used_at` DATETIME(3) DEFAULT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `is_deleted` TINYINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_api_key_hash` (`key_hash`),
  KEY `idx_api_key_tenant_user` (`tenant_id`, `user_id`, `status`, `is_deleted`),
  KEY `idx_api_key_department` (`department_id`),
  KEY `idx_api_key_prefix` (`key_prefix`),
  CONSTRAINT `fk_api_key_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenant` (`id`),
  CONSTRAINT `fk_api_key_department` FOREIGN KEY (`department_id`) REFERENCES `department` (`id`),
  CONSTRAINT `fk_api_key_user` FOREIGN KEY (`user_id`) REFERENCES `user` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Gateway API key metadata; key plaintext is shown once only';

-- ----------------------------------------------------------
-- 6. API key rate limits and quotas
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `api_key_rate_limit` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `api_key_id` BIGINT NOT NULL COMMENT 'API key id',
  `rpm_limit` INT NOT NULL DEFAULT 60 COMMENT 'Requests per minute',
  `tpm_limit` INT NOT NULL DEFAULT 100000 COMMENT 'Tokens per minute',
  `daily_req_limit` INT NOT NULL DEFAULT -1 COMMENT '-1 means unlimited',
  `daily_token_limit` INT NOT NULL DEFAULT -1 COMMENT '-1 means unlimited',
  `concurrent_limit` INT NOT NULL DEFAULT 0 COMMENT '0 means not enforced in Alpha',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_api_key_rate_limit_key` (`api_key_id`),
  CONSTRAINT `fk_rate_limit_api_key` FOREIGN KEY (`api_key_id`) REFERENCES `api_key` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Per Gateway API key RPM / TPM / daily quota policy';

-- ----------------------------------------------------------
-- 7. Balance snapshot source of truth
-- Unit: 1 / 100000 CNY. Example: 100 CNY = 10000000 units.
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `balance` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `entity_type` VARCHAR(16) NOT NULL COMMENT 'TENANT, USER, or API_KEY(optional sub-quota)',
  `entity_id` BIGINT NOT NULL COMMENT 'Tenant id or API key id',
  `balance_units` BIGINT NOT NULL DEFAULT 0 COMMENT 'Remaining micro-currency units',
  `frozen_units` BIGINT NOT NULL DEFAULT 0 COMMENT 'Reserved for future pre-hold / settlement',
  `currency` CHAR(3) NOT NULL DEFAULT 'CNY',
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_balance_entity` (`entity_type`, `entity_id`),
  KEY `idx_balance_amount` (`balance_units`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Tenant or API key balance in micro-currency units';

-- ----------------------------------------------------------
-- 8. Upstream provider channels
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `channel` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `name` VARCHAR(128) NOT NULL COMMENT 'Channel display name',
  `provider` VARCHAR(32) NOT NULL COMMENT 'openai, bailian, deepseek, azure, self_hosted',
  `base_url` VARCHAR(512) NOT NULL COMMENT 'OpenAI-compatible base URL',
  `weight` INT NOT NULL DEFAULT 10 COMMENT 'Weighted routing weight',
  `priority` INT NOT NULL DEFAULT 1 COMMENT 'Lower value means primary channel',
  `first_chunk_timeout_ms` INT NOT NULL DEFAULT 3000 COMMENT 'SSE first chunk timeout before failover',
  `connect_timeout_ms` INT NOT NULL DEFAULT 5000,
  `read_timeout_ms` INT NOT NULL DEFAULT 600000,
  `health_check_path` VARCHAR(255) DEFAULT NULL COMMENT 'Optional health probe path',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `is_deleted` TINYINT NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  KEY `idx_channel_provider_status` (`provider`, `status`, `is_deleted`),
  KEY `idx_channel_priority_weight` (`priority`, `weight`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Upstream LLM provider channel';

-- ----------------------------------------------------------
-- 9. Upstream provider API keys
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `channel_api_key` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `channel_id` BIGINT NOT NULL COMMENT 'Channel id',
  `name` VARCHAR(128) NOT NULL COMMENT 'Key alias / purpose',
  `upstream_key_encrypted` TEXT NOT NULL COMMENT 'AES-256-GCM encrypted upstream API key',
  `key_hash` CHAR(64) DEFAULT NULL COMMENT 'SHA-256 of plaintext key for idempotent dedup',
  `key_prefix` VARCHAR(32) DEFAULT NULL COMMENT 'Safe display prefix only',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled, 3-revoked, 4-expired',
  `expires_at` DATETIME(3) DEFAULT NULL COMMENT 'Supplier-side key expiry',
  `last_used_at` DATETIME(3) DEFAULT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_channel_api_key_channel` (`channel_id`, `status`),
  KEY `idx_channel_api_key_hash` (`key_hash`),
  CONSTRAINT `fk_channel_api_key_channel` FOREIGN KEY (`channel_id`) REFERENCES `channel` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Upstream provider API keys managed per channel';

-- ----------------------------------------------------------
-- 10. Model mapping: gateway model -> upstream model / channel
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `model_mapping` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `tenant_id` BIGINT DEFAULT NULL COMMENT 'Null means global mapping',
  `gateway_model_name` VARCHAR(128) NOT NULL COMMENT 'Client-facing model name',
  `model_type` VARCHAR(16) NOT NULL DEFAULT 'NAMED' COMMENT 'NAMED or CAPABILITY',
  `channel_id` BIGINT NOT NULL COMMENT 'Upstream channel id',
  `upstream_model_name` VARCHAR(128) NOT NULL COMMENT 'Provider model name',
  `weight` INT NOT NULL DEFAULT 10 COMMENT 'Weight among same gateway model mappings',
  `canary_percent` INT NOT NULL DEFAULT 0 COMMENT '0-100 canary percentage for Alpha routing',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_model_mapping_lookup` (`tenant_id`, `gateway_model_name`, `status`),
  KEY `idx_model_mapping_channel` (`channel_id`, `status`),
  CONSTRAINT `fk_model_mapping_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenant` (`id`),
  CONSTRAINT `fk_model_mapping_channel` FOREIGN KEY (`channel_id`) REFERENCES `channel` (`id`),
  CONSTRAINT `chk_model_mapping_canary` CHECK (`canary_percent` BETWEEN 0 AND 100)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Model routing mapping from Gateway model to upstream model';

-- ----------------------------------------------------------
-- 11. Model pricing
-- Unit: 1 / 100000 CNY per 1M tokens.
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `model_price` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `model_name` VARCHAR(128) NOT NULL COMMENT 'Gateway model name used for internal settlement',
  `channel_id` BIGINT NULL COMMENT 'Optional; NULL = capability model-level pricing',
  `channel_scope_key` BIGINT GENERATED ALWAYS AS (IFNULL(`channel_id`, 0)) STORED,
  `prompt_price_per_1m` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cache-miss prompt token price per 1M tokens',
  `prompt_price_cache_hit_per_1m` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cache-hit prompt token price per 1M tokens',
  `prompt_price_cache_write_per_1m` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cache-write prompt token price per 1M tokens',
  `completion_price_per_1m` BIGINT NOT NULL DEFAULT 0 COMMENT 'Completion token price per 1M tokens',
  `currency` CHAR(3) NOT NULL DEFAULT 'CNY',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1-enabled, 2-disabled',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_model_price_model_scope` (`model_name`, `channel_scope_key`),
  KEY `idx_model_price_channel` (`channel_id`, `status`),
  KEY `idx_model_price_status` (`status`),
  CONSTRAINT `fk_model_price_channel` FOREIGN KEY (`channel_id`) REFERENCES `channel` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Internal transfer pricing by Gateway model and channel';

-- ----------------------------------------------------------
-- 12. Request audit logs
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `request_log` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `trace_id` VARCHAR(64) NOT NULL COMMENT 'Gateway trace id',
  `request_id` VARCHAR(64) DEFAULT NULL COMMENT 'Client or upstream request id if available',
  `tenant_id` BIGINT DEFAULT NULL,
  `api_key_id` BIGINT DEFAULT NULL,
  `api_key_prefix` VARCHAR(32) DEFAULT NULL COMMENT 'Safe key prefix only',
  `model_name` VARCHAR(128) DEFAULT NULL,
  `channel_id` BIGINT DEFAULT NULL,
  `upstream_provider` VARCHAR(32) DEFAULT NULL,
  `stream` TINYINT NOT NULL DEFAULT 0 COMMENT '1-streaming, 0-non-streaming',
  `failover` TINYINT NOT NULL DEFAULT 0 COMMENT 'Whether failover happened',
  `prompt_tokens` INT NOT NULL DEFAULT 0,
  `completion_tokens` INT NOT NULL DEFAULT 0,
  `total_tokens` INT NOT NULL DEFAULT 0,
  `http_status` INT DEFAULT NULL,
  `error_code` VARCHAR(64) DEFAULT NULL,
  `ttfb_ms` INT DEFAULT NULL COMMENT 'Time to first byte/chunk',
  `duration_ms` INT DEFAULT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_request_log_trace` (`trace_id`),
  KEY `idx_request_log_tenant_created` (`tenant_id`, `created_at`),
  KEY `idx_request_log_api_key_created` (`api_key_id`, `created_at`),
  KEY `idx_request_log_channel_created` (`channel_id`, `created_at`),
  KEY `idx_request_log_status_created` (`http_status`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Per request audit log for Gateway calls';

-- ----------------------------------------------------------
-- 13. Failover events
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `failover_event` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `trace_id` VARCHAR(64) NOT NULL,
  `api_key_id` BIGINT DEFAULT NULL,
  `api_key_prefix` VARCHAR(32) DEFAULT NULL,
  `primary_channel_id` BIGINT DEFAULT NULL,
  `primary_upstream` VARCHAR(128) DEFAULT NULL,
  `fallback_channel_id` BIGINT DEFAULT NULL,
  `fallback_upstream` VARCHAR(128) DEFAULT NULL,
  `trigger_reason` VARCHAR(64) NOT NULL COMMENT 'first_chunk_timeout, upstream_error, circuit_open',
  `primary_elapsed_ms` INT DEFAULT NULL,
  `failover_success` TINYINT NOT NULL DEFAULT 0,
  `failover_ttfb_ms` INT DEFAULT NULL,
  `error_message` VARCHAR(1024) DEFAULT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_failover_trace` (`trace_id`),
  KEY `idx_failover_api_key_created` (`api_key_id`, `created_at`),
  KEY `idx_failover_primary_created` (`primary_channel_id`, `created_at`),
  KEY `idx_failover_fallback_created` (`fallback_channel_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='SSE first-chunk failover audit event';

-- ----------------------------------------------------------
-- 14. Billing event archive / idempotency record
-- Gateway emits BillingEvent to Kafka; Billing Engine can archive status here.
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `billing_event` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `event_id` VARCHAR(64) NOT NULL COMMENT 'Billing event id',
  `request_id` VARCHAR(64) NOT NULL COMMENT 'Idempotency key from Gateway request / trace',
  `trace_id` VARCHAR(64) NOT NULL,
  `tenant_id` BIGINT NOT NULL,
  `api_key_id` BIGINT NOT NULL,
  `channel_id` BIGINT NOT NULL,
  `model_name` VARCHAR(128) NOT NULL,
  `prompt_tokens` INT NOT NULL DEFAULT 0,
  `completion_tokens` INT NOT NULL DEFAULT 0,
  `total_tokens` INT NOT NULL DEFAULT 0,
  `cost_units` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cost in 1/100000 CNY units',
  `status` VARCHAR(32) NOT NULL DEFAULT 'PRODUCED' COMMENT 'PRODUCED, PENDING_DEDUCT, DEDUCTING, CONSUMED, RECONCILE_REQUIRED, FAILED, DLQ',
  `balance_entity_type` VARCHAR(16) DEFAULT NULL COMMENT 'TENANT or USER',
  `balance_entity_id` BIGINT DEFAULT NULL COMMENT 'Locked balance account id',
  `error_message` VARCHAR(1024) DEFAULT NULL,
  `occurred_at` DATETIME(3) NOT NULL COMMENT 'Gateway event time',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_billing_event_event` (`event_id`),
  UNIQUE KEY `uk_billing_event_tenant_request` (`tenant_id`, `request_id`),
  KEY `idx_billing_event_tenant_created` (`tenant_id`, `created_at`),
  KEY `idx_billing_event_api_key_created` (`api_key_id`, `created_at`),
  KEY `idx_billing_event_status_created` (`status`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='BillingEvent archive and idempotency table';

-- ----------------------------------------------------------
-- 15. Billing ledger
-- Supports request-level and future aggregate-level ledger records.
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `billing_ledger` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `ledger_no` VARCHAR(64) NOT NULL COMMENT 'Unique ledger number / idempotency key',
  `ledger_type` VARCHAR(32) NOT NULL DEFAULT 'REQUEST' COMMENT 'REQUEST or AGGREGATE',
  `event_id` VARCHAR(64) DEFAULT NULL COMMENT 'Request-level event id',
  `request_id` VARCHAR(64) DEFAULT NULL,
  `trace_id` VARCHAR(64) DEFAULT NULL,
  `tenant_id` BIGINT NOT NULL,
  `api_key_id` BIGINT NOT NULL,
  `channel_id` BIGINT NOT NULL,
  `model_name` VARCHAR(128) NOT NULL,
  `date_hour` CHAR(13) NOT NULL COMMENT 'UTC hour bucket, e.g. 2026-06-16T07',
  `prompt_tokens` BIGINT NOT NULL DEFAULT 0,
  `completion_tokens` BIGINT NOT NULL DEFAULT 0,
  `total_tokens` BIGINT NOT NULL DEFAULT 0,
  `prompt_cache_hit_tokens` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cache-hit prompt tokens',
  `prompt_cache_miss_tokens` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cache-miss prompt tokens',
  `prompt_cache_write_tokens` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cache-write prompt tokens',
  `request_count` BIGINT NOT NULL DEFAULT 1,
  `cost_units` BIGINT NOT NULL DEFAULT 0 COMMENT 'Deducted cost in 1/100000 CNY units',
  `balance_entity_type` VARCHAR(16) NOT NULL DEFAULT 'TENANT',
  `balance_entity_id` BIGINT NOT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_billing_ledger_no` (`ledger_no`),
  KEY `idx_billing_ledger_tenant_hour` (`tenant_id`, `date_hour`),
  KEY `idx_billing_ledger_api_key_hour` (`api_key_id`, `date_hour`),
  KEY `idx_billing_ledger_model_hour` (`model_name`, `date_hour`),
  KEY `idx_billing_ledger_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Billing deduction ledger';

-- ----------------------------------------------------------
-- 16. Configuration version for future Redis Pub/Sub cache invalidation
-- ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `config_version` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `config_type` VARCHAR(64) NOT NULL COMMENT 'API_KEY, CHANNEL, MODEL_MAPPING, MODEL_PRICE, RATE_LIMIT',
  `version` BIGINT NOT NULL DEFAULT 1,
  `last_event` VARCHAR(64) DEFAULT NULL COMMENT 'APIKEY_UPDATED, APIKEY_DISABLED, CHANNEL_WEIGHT_UPDATED',
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_config_version_type` (`config_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Control-plane config version for Gateway cache refresh';

-- ==========================================================
-- Local development seed data
-- ==========================================================

INSERT INTO `tenant` (`id`, `code`, `name`, `contact_email`, `manager`, `status`)
VALUES (1, 'default', '网关研发测试企业', 'gateway-admin@example.com', '平台管理员', 1)
ON DUPLICATE KEY UPDATE
  `code` = VALUES(`code`),
  `name` = VALUES(`name`),
  `contact_email` = VALUES(`contact_email`),
  `manager` = VALUES(`manager`),
  `status` = VALUES(`status`);

INSERT INTO `department` (`id`, `tenant_id`, `parent_id`, `code`, `name`, `status`)
VALUES
  (1, 1, NULL, 'rd', '研发部', 1),
  (2, 1, NULL, 'platform', '平台工程部', 1)
ON DUPLICATE KEY UPDATE
  `tenant_id` = VALUES(`tenant_id`),
  `parent_id` = VALUES(`parent_id`),
  `name` = VALUES(`name`),
  `status` = VALUES(`status`);

INSERT INTO `user` (`id`, `tenant_id`, `department_id`, `username`, `display_name`, `email`, `user_type`, `status`)
VALUES
  (1, 1, 1, 'test_employee_a', '测试员工A', 'test.employee.a@example.com', 'EMPLOYEE', 1),
  (2, 1, 2, 'demo_app', '演示应用', 'demo.app@example.com', 'APPLICATION', 1)
ON DUPLICATE KEY UPDATE
  `tenant_id` = VALUES(`tenant_id`),
  `department_id` = VALUES(`department_id`),
  `display_name` = VALUES(`display_name`),
  `email` = VALUES(`email`),
  `user_type` = VALUES(`user_type`),
  `status` = VALUES(`status`);

-- Password for both local admin users: password123
INSERT INTO `admin_user` (`id`, `username`, `password_hash`, `role`, `tenant_id`, `status`)
VALUES
  (1, 'admin', '$2a$10$hE4qy1BCFbcUn3dy1pAXLuU13CKk5JXWFVpyT/nBNnyC7EV8N5aZK', 'SUPER_ADMIN', NULL, 1),
  (2, 'tenant_user', '$2a$10$hE4qy1BCFbcUn3dy1pAXLuU13CKk5JXWFVpyT/nBNnyC7EV8N5aZK', 'TENANT_ADMIN', 1, 1)
ON DUPLICATE KEY UPDATE
  `password_hash` = VALUES(`password_hash`),
  `role` = VALUES(`role`),
  `tenant_id` = VALUES(`tenant_id`),
  `status` = VALUES(`status`);

-- Plaintext test key: sk-test-123456
-- SHA-256: 8b0c8b07ebf0592b2d69fa49e910242207bda0cc2c70d30b91d4e0e5a84e3153
INSERT INTO `api_key` (`id`, `tenant_id`, `department_id`, `user_id`, `billing_scope`, `name`, `key_prefix`, `key_hash`, `allowed_models`, `status`)
VALUES
  (1, 1, 1, 1, 'USER', '研发部联调 Key', 'sk-test...', '8b0c8b07ebf0592b2d69fa49e910242207bda0cc2c70d30b91d4e0e5a84e3153', JSON_ARRAY('gpt-4', 'deepseek-chat'), 1)
ON DUPLICATE KEY UPDATE
  `tenant_id` = VALUES(`tenant_id`),
  `department_id` = VALUES(`department_id`),
  `user_id` = VALUES(`user_id`),
  `billing_scope` = VALUES(`billing_scope`),
  `name` = VALUES(`name`),
  `key_prefix` = VALUES(`key_prefix`),
  `allowed_models` = VALUES(`allowed_models`),
  `status` = VALUES(`status`);

INSERT INTO `api_key_rate_limit` (`id`, `api_key_id`, `rpm_limit`, `tpm_limit`, `daily_req_limit`, `daily_token_limit`, `concurrent_limit`, `status`)
VALUES (1, 1, 100, 50000, 10000, 2000000, 0, 1)
ON DUPLICATE KEY UPDATE
  `rpm_limit` = VALUES(`rpm_limit`),
  `tpm_limit` = VALUES(`tpm_limit`),
  `daily_req_limit` = VALUES(`daily_req_limit`),
  `daily_token_limit` = VALUES(`daily_token_limit`),
  `concurrent_limit` = VALUES(`concurrent_limit`),
  `status` = VALUES(`status`);

-- 100 CNY = 10,000,000 units.
INSERT INTO `balance` (`id`, `entity_type`, `entity_id`, `balance_units`, `frozen_units`, `currency`)
VALUES
  (1, 'TENANT', 1, 10000000, 0, 'CNY'),
  (2, 'USER', 1, 1000000, 0, 'CNY')
ON DUPLICATE KEY UPDATE
  `balance_units` = VALUES(`balance_units`),
  `frozen_units` = VALUES(`frozen_units`),
  `currency` = VALUES(`currency`);

INSERT INTO `channel` (
  `id`, `name`, `provider`, `base_url`, `weight`, `priority`,
  `first_chunk_timeout_ms`, `connect_timeout_ms`, `read_timeout_ms`, `health_check_path`, `status`
)
VALUES
  (1, '阿里百炼主渠道', 'bailian', 'https://dashscope.aliyuncs.com/compatible-mode/v1', 10, 1, 3000, 5000, 600000, '/models', 1),
  (2, 'DeepSeek 备用渠道', 'deepseek', 'https://api.deepseek.com', 10, 2, 3000, 5000, 600000, '/models', 1)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`),
  `provider` = VALUES(`provider`),
  `base_url` = VALUES(`base_url`),
  `weight` = VALUES(`weight`),
  `priority` = VALUES(`priority`),
  `first_chunk_timeout_ms` = VALUES(`first_chunk_timeout_ms`),
  `connect_timeout_ms` = VALUES(`connect_timeout_ms`),
  `read_timeout_ms` = VALUES(`read_timeout_ms`),
  `health_check_path` = VALUES(`health_check_path`),
  `status` = VALUES(`status`);

INSERT INTO `channel_api_key` (`id`, `channel_id`, `name`, `upstream_key_encrypted`, `key_hash`, `key_prefix`, `status`)
VALUES
  (1, 1, '阿里百炼默认 Key', 'ENCRYPTED_DUMMY_BAILIAN_KEY', NULL, 'dummy...', 1),
  (2, 2, 'DeepSeek 默认 Key', 'ENCRYPTED_DUMMY_DEEPSEEK_KEY', NULL, 'dummy...', 1)
ON DUPLICATE KEY UPDATE
  `channel_id` = VALUES(`channel_id`),
  `name` = VALUES(`name`),
  `upstream_key_encrypted` = VALUES(`upstream_key_encrypted`),
  `key_hash` = VALUES(`key_hash`),
  `key_prefix` = VALUES(`key_prefix`),
  `status` = VALUES(`status`);

INSERT INTO `model_mapping` (`id`, `tenant_id`, `gateway_model_name`, `model_type`, `channel_id`, `upstream_model_name`, `weight`, `canary_percent`, `status`)
VALUES
  (1, NULL, 'gpt-4', 'NAMED', 1, 'qwen-max', 10, 0, 1),
  (2, NULL, 'gpt-4', 'NAMED', 2, 'deepseek-chat', 10, 0, 1),
  (3, NULL, 'deepseek-chat', 'NAMED', 2, 'deepseek-chat', 10, 0, 1),
  (4, NULL, 'text-budget', 'CAPABILITY', 1, 'qwen-turbo', 10, 0, 1),
  (5, NULL, 'text-budget', 'CAPABILITY', 2, 'deepseek-chat', 10, 0, 1)
ON DUPLICATE KEY UPDATE
  `tenant_id` = VALUES(`tenant_id`),
  `gateway_model_name` = VALUES(`gateway_model_name`),
  `model_type` = VALUES(`model_type`),
  `channel_id` = VALUES(`channel_id`),
  `upstream_model_name` = VALUES(`upstream_model_name`),
  `weight` = VALUES(`weight`),
  `canary_percent` = VALUES(`canary_percent`),
  `status` = VALUES(`status`);

INSERT INTO `model_price` (
  `id`, `model_name`, `channel_id`, `prompt_price_per_1m`, `prompt_price_cache_hit_per_1m`,
  `prompt_price_cache_write_per_1m`, `completion_price_per_1m`, `currency`, `status`
)
VALUES
  (1, 'gpt-4', 1, 4000000, 2000000, 5000000, 12000000, 'CNY', 1),
  (2, 'gpt-4', 2, 3500000, 1500000, 4000000, 10000000, 'CNY', 1),
  (3, 'deepseek-chat', 2, 1000000, 0, 1000000, 2000000, 'CNY', 1),
  (4, 'text-budget', NULL, 500000, 0, 500000, 1000000, 'CNY', 1)
ON DUPLICATE KEY UPDATE
  `channel_id` = VALUES(`channel_id`),
  `prompt_price_per_1m` = VALUES(`prompt_price_per_1m`),
  `prompt_price_cache_hit_per_1m` = VALUES(`prompt_price_cache_hit_per_1m`),
  `prompt_price_cache_write_per_1m` = VALUES(`prompt_price_cache_write_per_1m`),
  `completion_price_per_1m` = VALUES(`completion_price_per_1m`),
  `currency` = VALUES(`currency`),
  `status` = VALUES(`status`);

INSERT INTO `config_version` (`config_type`, `version`, `last_event`)
VALUES
  ('API_KEY', 1, 'INIT'),
  ('CHANNEL', 1, 'INIT'),
  ('MODEL_MAPPING', 1, 'INIT'),
  ('RATE_LIMIT', 1, 'INIT')
ON DUPLICATE KEY UPDATE
  `version` = VALUES(`version`),
  `last_event` = VALUES(`last_event`);
