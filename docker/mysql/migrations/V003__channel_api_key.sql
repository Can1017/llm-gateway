-- ==========================================================
-- V003: Split upstream provider keys from channel metadata
-- Execute manually against ark_gateway after V002.
-- ==========================================================

USE `ark_gateway`;

-- 1) Upstream provider API keys now have their own lifecycle.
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

-- 2) Backfill existing one-key-per-channel data into channel_api_key.
INSERT INTO `channel_api_key` (`channel_id`, `name`, `upstream_key_encrypted`, `status`)
SELECT c.`id`, CONCAT(c.`name`, ' 默认 Key'), c.`upstream_key_encrypted`, c.`status`
FROM `channel` c
WHERE c.`upstream_key_encrypted` IS NOT NULL
  AND NOT EXISTS (
    SELECT 1
    FROM `channel_api_key` k
    WHERE k.`channel_id` = c.`id`
      AND k.`name` = CONCAT(c.`name`, ' 默认 Key')
  );

-- 3) Channel metadata no longer owns upstream provider keys.
ALTER TABLE `channel`
  DROP COLUMN `upstream_key_encrypted`;
