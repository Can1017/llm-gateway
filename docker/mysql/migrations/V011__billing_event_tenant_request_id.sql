-- Scope billing_event request_id uniqueness to tenant_id without changing raw request_id format,
-- lock balance target columns on billing_event, and move legacy PENDING_DEDUCT rows (which may
-- already have deducted Redis under pre-v3 code) into DEDUCTING so recovery checks Redis proof.
UPDATE `billing_event`
SET `status` = 'DEDUCTING',
    `error_message` = COALESCE(`error_message`, 'migrated_legacy_pending_deduct')
WHERE `status` = 'PENDING_DEDUCT';

ALTER TABLE `billing_event`
  DROP INDEX `uk_billing_event_request`,
  ADD UNIQUE KEY `uk_billing_event_tenant_request` (`tenant_id`, `request_id`),
  ADD COLUMN `balance_entity_type` VARCHAR(16) DEFAULT NULL COMMENT 'TENANT or USER' AFTER `status`,
  ADD COLUMN `balance_entity_id` BIGINT DEFAULT NULL COMMENT 'Locked balance account id' AFTER `balance_entity_type`;
