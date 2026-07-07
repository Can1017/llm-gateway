-- V009: Cache-aware token dimensions on billing ledger (Phase 2.7 Billing Engine)

ALTER TABLE `billing_ledger`
  ADD COLUMN `prompt_cache_hit_tokens` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cache-hit prompt tokens' AFTER `total_tokens`,
  ADD COLUMN `prompt_cache_miss_tokens` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cache-miss prompt tokens' AFTER `prompt_cache_hit_tokens`,
  ADD COLUMN `prompt_cache_write_tokens` BIGINT NOT NULL DEFAULT 0 COMMENT 'Cache-write prompt tokens' AFTER `prompt_cache_miss_tokens`;
