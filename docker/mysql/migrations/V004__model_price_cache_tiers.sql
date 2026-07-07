-- ==========================================================
-- V004: Cache-aware model pricing tiers
-- Execute manually against ark_gateway after V003.
-- ==========================================================

USE `ark_gateway`;

ALTER TABLE `model_price`
  ADD COLUMN `prompt_price_cache_hit_per_1m` BIGINT NOT NULL DEFAULT 0
    COMMENT 'Prompt token price per 1M tokens when upstream cache is hit'
    AFTER `prompt_price_per_1m`,
  ADD COLUMN `prompt_price_cache_write_per_1m` BIGINT NOT NULL DEFAULT 0
    COMMENT 'Prompt token price per 1M tokens when upstream cache is written'
    AFTER `prompt_price_cache_hit_per_1m`;

-- Preserve existing behavior for cache-write/miss until admins configure provider-specific prices.
UPDATE `model_price`
SET `prompt_price_cache_write_per_1m` = `prompt_price_per_1m`
WHERE `prompt_price_cache_write_per_1m` = 0;
