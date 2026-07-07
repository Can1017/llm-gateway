-- ==========================================================
-- V010: Optional channel_id for capability model-level pricing
-- Execute manually against ark_gateway after V009.
-- ==========================================================

USE `ark_gateway`;

ALTER TABLE `model_price`
  DROP FOREIGN KEY `fk_model_price_channel`;

ALTER TABLE `model_price`
  DROP INDEX `uk_model_price_model_channel`;

ALTER TABLE `model_price`
  MODIFY COLUMN `channel_id` BIGINT NULL COMMENT 'Optional; NULL = capability model-level pricing';

ALTER TABLE `model_price`
  ADD COLUMN `channel_scope_key` BIGINT GENERATED ALWAYS AS (IFNULL(`channel_id`, 0)) STORED
    AFTER `channel_id`;

ALTER TABLE `model_price`
  ADD UNIQUE KEY `uk_model_price_model_scope` (`model_name`, `channel_scope_key`),
  ADD CONSTRAINT `fk_model_price_channel` FOREIGN KEY (`channel_id`) REFERENCES `channel` (`id`);

INSERT INTO `model_price` (
  `model_name`, `channel_id`, `prompt_price_per_1m`, `prompt_price_cache_hit_per_1m`,
  `prompt_price_cache_write_per_1m`, `completion_price_per_1m`, `currency`, `status`
)
VALUES ('text-budget', NULL, 500000, 0, 500000, 1000000, 'CNY', 1)
ON DUPLICATE KEY UPDATE
  `prompt_price_per_1m` = VALUES(`prompt_price_per_1m`),
  `prompt_price_cache_hit_per_1m` = VALUES(`prompt_price_cache_hit_per_1m`),
  `prompt_price_cache_write_per_1m` = VALUES(`prompt_price_cache_write_per_1m`),
  `completion_price_per_1m` = VALUES(`completion_price_per_1m`),
  `currency` = VALUES(`currency`),
  `status` = VALUES(`status`);
