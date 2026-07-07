-- Phase 2.1: dual-track model routing (named models + capability abstractions).

ALTER TABLE `model_mapping`
  ADD COLUMN `model_type` VARCHAR(16) NOT NULL DEFAULT 'NAMED'
    COMMENT 'NAMED (explicit model) or CAPABILITY (virtual capability label)'
    AFTER `gateway_model_name`;

ALTER TABLE `api_key`
  ADD COLUMN `model_access_tier` VARCHAR(32) NOT NULL DEFAULT 'CAPABILITY_ONLY'
    COMMENT 'NAMED_AND_CAPABILITY (privileged), CAPABILITY_ONLY (standard)'
    AFTER `allowed_models`;

-- Capability label example: text-budget fans out to multiple upstream channels.
INSERT INTO `model_mapping` (
  `tenant_id`, `gateway_model_name`, `model_type`, `channel_id`, `upstream_model_name`, `weight`, `canary_percent`, `status`
)
VALUES
  (NULL, 'text-budget', 'CAPABILITY', 1, 'qwen-turbo', 10, 0, 1),
  (NULL, 'text-budget', 'CAPABILITY', 2, 'deepseek-chat', 10, 0, 1)
ON DUPLICATE KEY UPDATE
  `model_type` = VALUES(`model_type`),
  `upstream_model_name` = VALUES(`upstream_model_name`),
  `weight` = VALUES(`weight`),
  `canary_percent` = VALUES(`canary_percent`),
  `status` = VALUES(`status`);
