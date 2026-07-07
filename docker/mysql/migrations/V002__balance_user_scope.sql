-- ==========================================================
-- V002: Tenant/User balance scope
-- Execute manually against ark_gateway after V001/init.sql.
-- ==========================================================

USE `ark_gateway`;

-- 1) ApiKey billing route: TENANT pool or USER pool
ALTER TABLE `api_key`
  ADD COLUMN `billing_scope` VARCHAR(16) NOT NULL DEFAULT 'TENANT'
    COMMENT 'TENANT or USER; decides which balance pool Gateway/Billing deducts from'
    AFTER `user_id`;

-- 2) Balance entity type now supports USER (internal user budget pool)
ALTER TABLE `balance`
  MODIFY COLUMN `entity_type` VARCHAR(16) NOT NULL
    COMMENT 'TENANT, USER, or API_KEY(optional sub-quota)';

-- 3) Backfill billing_scope for existing keys
UPDATE `api_key`
SET `billing_scope` = 'USER'
WHERE `user_id` IS NOT NULL;

UPDATE `api_key`
SET `billing_scope` = 'TENANT'
WHERE `user_id` IS NULL;

-- 4) Initialize USER balance rows for existing internal users (idempotent)
INSERT INTO `balance` (`entity_type`, `entity_id`, `balance_units`, `frozen_units`, `currency`)
SELECT 'USER', u.`id`, 0, 0, 'CNY'
FROM `user` u
WHERE u.`is_deleted` = 0
  AND NOT EXISTS (
    SELECT 1
    FROM `balance` b
    WHERE b.`entity_type` = 'USER'
      AND b.`entity_id` = u.`id`
  );

-- 5) Ensure every active tenant has a TENANT balance row (idempotent)
INSERT INTO `balance` (`entity_type`, `entity_id`, `balance_units`, `frozen_units`, `currency`)
SELECT 'TENANT', t.`id`, 0, 0, 'CNY'
FROM `tenant` t
WHERE t.`is_deleted` = 0
  AND NOT EXISTS (
    SELECT 1
    FROM `balance` b
    WHERE b.`entity_type` = 'TENANT'
      AND b.`entity_id` = t.`id`
  );

-- Optional: if you previously used API_KEY-level balance and want to migrate to USER/TENANT only,
-- inspect rows with entity_type = 'API_KEY' and reconcile manually before deprecating them.
