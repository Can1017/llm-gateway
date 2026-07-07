-- Phase 1.5: decouple rate limit and model access policies from API keys.

CREATE TABLE IF NOT EXISTS `rate_limit_policy` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `tenant_id` BIGINT NOT NULL,
  `name` VARCHAR(128) NOT NULL COMMENT 'Policy name, e.g. R&D default',
  `rpm_limit` INT DEFAULT NULL COMMENT 'NULL = unlimited',
  `tpm_limit` INT DEFAULT NULL COMMENT 'NULL = unlimited',
  `daily_req_limit` INT DEFAULT NULL COMMENT 'NULL = unlimited',
  `daily_tok_limit` INT DEFAULT NULL COMMENT 'NULL = unlimited',
  `concurrent_limit` INT DEFAULT 0 COMMENT '0 = unlimited',
  `is_enabled` TINYINT NOT NULL DEFAULT 1,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_rate_limit_policy_tenant_name` (`tenant_id`, `name`),
  CONSTRAINT `fk_rate_limit_policy_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenant` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Reusable rate limit policy template';

CREATE TABLE IF NOT EXISTS `model_access_policy` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `tenant_id` BIGINT NOT NULL,
  `name` VARCHAR(128) NOT NULL COMMENT 'Policy name',
  `allowed_models` JSON NOT NULL COMMENT 'Allowed model patterns, ["*"] means all',
  `denied_models` JSON DEFAULT NULL COMMENT 'Denied models; deny wins over allow',
  `is_enabled` TINYINT NOT NULL DEFAULT 1,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_model_access_policy_tenant_name` (`tenant_id`, `name`),
  CONSTRAINT `fk_model_access_policy_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenant` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Reusable model access policy template';

ALTER TABLE `api_key`
  ADD COLUMN `rate_limit_policy_id` BIGINT DEFAULT NULL COMMENT 'FK rate_limit_policy.id; NULL uses inline rate limit only',
  ADD COLUMN `model_access_policy_id` BIGINT DEFAULT NULL COMMENT 'FK model_access_policy.id; NULL uses inline allowed_models only',
  ADD KEY `idx_api_key_rate_limit_policy` (`rate_limit_policy_id`),
  ADD KEY `idx_api_key_model_access_policy` (`model_access_policy_id`),
  ADD CONSTRAINT `fk_api_key_rate_limit_policy` FOREIGN KEY (`rate_limit_policy_id`) REFERENCES `rate_limit_policy` (`id`),
  ADD CONSTRAINT `fk_api_key_model_access_policy` FOREIGN KEY (`model_access_policy_id`) REFERENCES `model_access_policy` (`id`);

ALTER TABLE `api_key_rate_limit`
  MODIFY COLUMN `rpm_limit` INT DEFAULT NULL COMMENT 'NULL inherits from rate limit policy when linked',
  MODIFY COLUMN `tpm_limit` INT DEFAULT NULL COMMENT 'NULL inherits from rate limit policy when linked',
  MODIFY COLUMN `daily_req_limit` INT DEFAULT NULL COMMENT 'NULL inherits from rate limit policy when linked',
  MODIFY COLUMN `daily_token_limit` INT DEFAULT NULL COMMENT 'NULL inherits from rate limit policy when linked';
