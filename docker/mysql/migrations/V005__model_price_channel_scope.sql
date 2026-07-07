-- ==========================================================
-- V005: Bind model_price to upstream channel
-- Execute manually against ark_gateway after V004.
-- ==========================================================

USE `ark_gateway`;

ALTER TABLE `model_price`
  ADD COLUMN `channel_id` BIGINT NULL COMMENT 'Upstream channel id for channel-scoped pricing'
    AFTER `model_name`;

-- Backfill from the first enabled model_mapping per gateway model name.
UPDATE `model_price` mp
JOIN (
  SELECT `gateway_model_name`, MIN(`channel_id`) AS `channel_id`
  FROM `model_mapping`
  WHERE `status` = 1
  GROUP BY `gateway_model_name`
) mm ON mp.`model_name` = mm.`gateway_model_name`
SET mp.`channel_id` = mm.`channel_id`
WHERE mp.`channel_id` IS NULL;

ALTER TABLE `model_price`
  MODIFY COLUMN `channel_id` BIGINT NOT NULL COMMENT 'Upstream channel id for channel-scoped pricing';

ALTER TABLE `model_price`
  DROP INDEX `uk_model_price_name`,
  ADD UNIQUE KEY `uk_model_price_model_channel` (`model_name`, `channel_id`),
  ADD KEY `idx_model_price_channel` (`channel_id`, `status`),
  ADD CONSTRAINT `fk_model_price_channel` FOREIGN KEY (`channel_id`) REFERENCES `channel` (`id`);
