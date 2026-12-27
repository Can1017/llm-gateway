package com.arkgateway.billing.persistence;

import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.domain.BillingTime;
import com.arkgateway.billing.redis.BatchBalanceDeductor;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.sql.Timestamp;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.HexFormat;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

/**
 * Authoritative billing_event archive using MySQL event_id and (tenant_id, request_id) uniqueness.
 * State machine:
 *   PENDING_DEDUCT (locked cost_units + balance target, Redis not yet called)
 *     -> DEDUCTING (about to invoke Redis Lua)
 *       -> CONSUMED (Redis deduction confirmed by Lua reply or live proof)
 *       -> RECONCILE_REQUIRED (Redis proof expired/mismatched or balance target conflict; never auto re-deducts)
 */
@Component
public class BillingEventArchiveWriter {

    private static final Logger log = LoggerFactory.getLogger(BillingEventArchiveWriter.class);
    public static final String STATUS_PENDING_DEDUCT = "PENDING_DEDUCT";
    public static final String STATUS_DEDUCTING = "DEDUCTING";
    public static final String STATUS_CONSUMED = "CONSUMED";
    public static final String STATUS_RECONCILE_REQUIRED = "RECONCILE_REQUIRED";

    private static final String INSERT_WITH_TARGET_SQL = """
            INSERT IGNORE INTO billing_event (
                event_id, request_id, trace_id, tenant_id, api_key_id,
                channel_id, model_name, prompt_tokens, completion_tokens,
                total_tokens, cost_units, status, balance_entity_type, balance_entity_id, occurred_at
            ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
            """;

    private static final String INSERT_LEGACY_SQL = """
            INSERT IGNORE INTO billing_event (
                event_id, request_id, trace_id, tenant_id, api_key_id,
                channel_id, model_name, prompt_tokens, completion_tokens,
                total_tokens, cost_units, status, occurred_at
            ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
            """;

    private static final String SELECT_WITH_TARGET_SQL = """
            SELECT event_id, request_id, tenant_id, cost_units, status, balance_entity_type, balance_entity_id
            FROM billing_event
            WHERE event_id = ? OR (tenant_id = ? AND request_id = ?)
            LIMIT 1
            """;

    private static final String SELECT_LEGACY_SQL = """
            SELECT event_id, request_id, tenant_id, cost_units, status
            FROM billing_event
            WHERE event_id = ? OR (tenant_id = ? AND request_id = ?)
            LIMIT 1
            """;

    private static final String SELECT_LEDGER_TARGET_SQL = """
            SELECT DISTINCT balance_entity_type, balance_entity_id
            FROM billing_ledger
            WHERE tenant_id = ? AND api_key_id = ? AND channel_id = ? AND model_name = ?
            """;

    private static final String MARK_DEDUCTING_SQL = """
            UPDATE billing_event
            SET status = ?
            WHERE event_id = ? AND status = ?
            """;

    private static final String MARK_CONSUMED_SQL = """
            UPDATE billing_event
            SET status = ?, error_message = NULL
            WHERE event_id = ? AND status IN (?, ?)
            """;

    private static final String MARK_RECONCILE_REQUIRED_SQL = """
            UPDATE billing_event
            SET status = ?, error_message = ?
            WHERE event_id = ? AND status IN (?, ?)
            """;

    private static final String CHECK_TARGET_COLUMNS_SQL = """
            SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
            WHERE TABLE_SCHEMA = DATABASE()
              AND TABLE_NAME = 'billing_event'
              AND COLUMN_NAME IN ('balance_entity_type', 'balance_entity_id')
            """;

    private final JdbcTemplate jdbcTemplate;
    private volatile Boolean hasBalanceTargetColumns;

    public BillingEventArchiveWriter(JdbcTemplate jdbcTemplate) {
        this.jdbcTemplate = jdbcTemplate;
    }

    /**
     * Keeps raw request_id identical across fresh and migrated tables (scoped by tenant_id column
     * and the composite unique key uk_billing_event_tenant_request). Only hashes if > 64 chars.
     */
    public static String normalizedRequestId(BillingEvent event) {
        String raw = (event.requestId() != null && !event.requestId().isBlank())
                ? event.requestId().trim()
                : event.eventId();
        if (raw.length() <= 64) {
            return raw;
        }
        try {
            byte[] digest = MessageDigest.getInstance("SHA-256")
                    .digest(raw.getBytes(StandardCharsets.UTF_8));
            return "REQ-" + HexFormat.of().formatHex(digest).substring(0, 60);
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("SHA-256 algorithm is unavailable", ex);
        }
    }

    public static String existingMapRequestKey(BillingEvent event) {
        return event.tenantId() + ":" + normalizedRequestId(event);
    }

    public Map<String, ExistingEventRow> findExistingByEventOrRequest(List<BillingEvent> events) {
        if (events == null || events.isEmpty()) {
            return Map.of();
        }
        Map<String, ExistingEventRow> found = new HashMap<>();
        for (BillingEvent event : events) {
            String requestId = normalizedRequestId(event);
            List<ExistingEventRow> rows = queryExisting(event.eventId(), event.tenantId(), requestId);
            if (!rows.isEmpty()) {
                ExistingEventRow row = rows.get(0);
                found.putIfAbsent(row.eventId(), row);
                found.putIfAbsent(row.tenantId() + ":" + row.requestId(), row);
            }
        }
        return found;
    }

    public ArchiveOutcome insertOrLoad(List<BatchBalanceDeductor.EventCharge> charges) {
        if (charges == null || charges.isEmpty()) {
            return ArchiveOutcome.empty();
        }
        boolean storeTarget = balanceTargetColumnsExist();
        Set<BatchBalanceDeductor.EventCharge> newlyInserted =
                Collections.newSetFromMap(new IdentityHashMap<>());
        List<BatchBalanceDeductor.EventCharge> pendingDeduct = new ArrayList<>();
        List<BatchBalanceDeductor.EventCharge> inDoubtDeducting = new ArrayList<>();
        List<BillingEvent> conflictEvents = new ArrayList<>();

        for (BatchBalanceDeductor.EventCharge charge : charges) {
            BillingEvent event = charge.event();
            String requestId = normalizedRequestId(event);
            String traceId = RequestLogWriter.resolveTraceId(event);
            String entityType = charge.balanceTarget().entityType().toUpperCase();
            long entityId = charge.balanceTarget().entityId();

            int rows = storeTarget
                    ? jdbcTemplate.update(
                            INSERT_WITH_TARGET_SQL,
                            event.eventId(), requestId, traceId, event.tenantId(), event.apiKeyId(),
                            event.channelId(), event.modelName(), event.safePromptTokens(),
                            event.safeCompletionTokens(), Math.max(0, event.totalTokens()),
                            charge.costUnits(), STATUS_PENDING_DEDUCT, entityType, entityId,
                            Timestamp.valueOf(BillingTime.localDateTimeUtc(event.timestamp()))
                    )
                    : jdbcTemplate.update(
                            INSERT_LEGACY_SQL,
                            event.eventId(), requestId, traceId, event.tenantId(), event.apiKeyId(),
                            event.channelId(), event.modelName(), event.safePromptTokens(),
                            event.safeCompletionTokens(), Math.max(0, event.totalTokens()),
                            charge.costUnits(), STATUS_PENDING_DEDUCT,
                            Timestamp.valueOf(BillingTime.localDateTimeUtc(event.timestamp()))
                    );
            if (rows > 0) {
                newlyInserted.add(charge);
                pendingDeduct.add(charge);
                continue;
            }

            List<ExistingEventRow> existingRows = queryExisting(event.eventId(), event.tenantId(), requestId);
            if (existingRows.isEmpty()) {
                log.warn("billing_event insert ignored but existing row not found eventId={} tenantId={} requestId={}",
                        event.eventId(), event.tenantId(), requestId);
                conflictEvents.add(event);
                continue;
            }
            ExistingEventRow existing = existingRows.get(0);
            if (!event.eventId().equals(existing.eventId()) || existing.tenantId() != event.tenantId()) {
                log.warn("identity conflict: skipping eventId={} tenantId={} requestId={} existingEventId={} existingTenantId={}",
                        event.eventId(), event.tenantId(), requestId, existing.eventId(), existing.tenantId());
                conflictEvents.add(event);
                continue;
            }

            if (STATUS_PENDING_DEDUCT.equalsIgnoreCase(existing.status())
                    || STATUS_DEDUCTING.equalsIgnoreCase(existing.status())) {
                String conflictReason = checkBalanceTargetConflict(event, existing, entityType, entityId);
                if (conflictReason != null) {
                    log.error("balance target conflict for eventId={}: {}", event.eventId(), conflictReason);
                    markReconcileRequired(Map.of(event.eventId(), conflictReason));
                    conflictEvents.add(event);
                    continue;
                }
                BatchBalanceDeductor.EventCharge lockedCharge = new BatchBalanceDeductor.EventCharge(
                        event, charge.balanceTarget(), existing.costUnits()
                );
                if (STATUS_PENDING_DEDUCT.equalsIgnoreCase(existing.status())) {
                    log.info("resuming PENDING_DEDUCT eventId={} with locked costUnits={} (current calc={})",
                            event.eventId(), existing.costUnits(), charge.costUnits());
                    pendingDeduct.add(lockedCharge);
                } else {
                    log.warn("found in-doubt DEDUCTING eventId={} with locked costUnits={} - verifying Redis proof",
                            event.eventId(), existing.costUnits());
                    inDoubtDeducting.add(lockedCharge);
                }
            } else {
                log.debug("skipping already {} eventId={}", existing.status(), event.eventId());
            }
        }
        log.info("billing event archive completed total={} newlyInserted={} pendingDeduct={} inDoubt={} conflicts={}",
                charges.size(), newlyInserted.size(), pendingDeduct.size(),
                inDoubtDeducting.size(), conflictEvents.size());
        return new ArchiveOutcome(newlyInserted, pendingDeduct, inDoubtDeducting, conflictEvents);
    }

    public void markDeducting(List<String> eventIds) {
        if (eventIds == null || eventIds.isEmpty()) {
            return;
        }
        jdbcTemplate.batchUpdate(MARK_DEDUCTING_SQL, eventIds, eventIds.size(), (ps, eventId) -> {
            ps.setString(1, STATUS_DEDUCTING);
            ps.setString(2, eventId);
            ps.setString(3, STATUS_PENDING_DEDUCT);
        });
        log.info("marked billing events DEDUCTING count={}", eventIds.size());
    }

    public void markConsumed(List<String> eventIds) {
        if (eventIds == null || eventIds.isEmpty()) {
            return;
        }
        jdbcTemplate.batchUpdate(MARK_CONSUMED_SQL, eventIds, eventIds.size(), (ps, eventId) -> {
            ps.setString(1, STATUS_CONSUMED);
            ps.setString(2, eventId);
            ps.setString(3, STATUS_DEDUCTING);
            ps.setString(4, STATUS_PENDING_DEDUCT);
        });
        log.info("marked billing events CONSUMED count={}", eventIds.size());
    }

    public void markReconcileRequired(Map<String, String> eventErrors) {
        if (eventErrors == null || eventErrors.isEmpty()) {
            return;
        }
        List<Map.Entry<String, String>> entries = List.copyOf(eventErrors.entrySet());
        jdbcTemplate.batchUpdate(MARK_RECONCILE_REQUIRED_SQL, entries, entries.size(), (ps, entry) -> {
            String msg = entry.getValue() == null ? "deduct_in_doubt" : entry.getValue();
            if (msg.length() > 1000) {
                msg = msg.substring(0, 1000);
            }
            ps.setString(1, STATUS_RECONCILE_REQUIRED);
            ps.setString(2, msg);
            ps.setString(3, entry.getKey());
            ps.setString(4, STATUS_PENDING_DEDUCT);
            ps.setString(5, STATUS_DEDUCTING);
        });
        log.error("marked billing events RECONCILE_REQUIRED count={} events={}",
                entries.size(), eventErrors.keySet());
    }

    private String checkBalanceTargetConflict(
            BillingEvent event,
            ExistingEventRow existing,
            String actualType,
            long actualId
    ) {
        String expectedType = existing.balanceEntityType();
        Long expectedId = existing.balanceEntityId();
        if (expectedType == null || expectedId == null) {
            // Fallback for historical rows inserted before target columns were added
            List<TargetPair> targets = jdbcTemplate.query(
                    SELECT_LEDGER_TARGET_SQL,
                    (rs, rowNum) -> new TargetPair(
                            rs.getString("balance_entity_type"),
                            rs.getLong("balance_entity_id")
                    ),
                    event.tenantId(), event.apiKeyId(), event.channelId(), event.modelName()
            );
            if (targets.size() == 1) {
                expectedType = targets.get(0).type();
                expectedId = targets.get(0).id();
            } else {
                return null;
            }
        }
        if (expectedType != null && expectedId != null
                && (!expectedType.equalsIgnoreCase(actualType) || expectedId != actualId)) {
            return "balance_target_conflict:expected=" + expectedType + ":" + expectedId
                    + ",actual=" + actualType + ":" + actualId;
        }
        return null;
    }

    private List<ExistingEventRow> queryExisting(String eventId, long tenantId, String requestId) {
        if (balanceTargetColumnsExist()) {
            return jdbcTemplate.query(
                    SELECT_WITH_TARGET_SQL,
                    (rs, rowNum) -> {
                        Object rawEntityId = rs.getObject("balance_entity_id");
                        Long entityId = rawEntityId instanceof Number n ? n.longValue() : null;
                        return new ExistingEventRow(
                                rs.getString("event_id"),
                                rs.getString("request_id"),
                                rs.getLong("tenant_id"),
                                rs.getLong("cost_units"),
                                rs.getString("status"),
                                rs.getString("balance_entity_type"),
                                entityId
                        );
                    },
                    eventId, tenantId, requestId
            );
        }
        return jdbcTemplate.query(
                SELECT_LEGACY_SQL,
                (rs, rowNum) -> new ExistingEventRow(
                        rs.getString("event_id"),
                        rs.getString("request_id"),
                        rs.getLong("tenant_id"),
                        rs.getLong("cost_units"),
                        rs.getString("status"),
                        null,
                        null
                ),
                eventId, tenantId, requestId
        );
    }

    private boolean balanceTargetColumnsExist() {
        Boolean cached = hasBalanceTargetColumns;
        if (cached != null) {
            return cached;
        }
        Integer count = jdbcTemplate.queryForObject(CHECK_TARGET_COLUMNS_SQL, Integer.class);
        boolean exists = count != null && count == 2;
        hasBalanceTargetColumns = exists;
        return exists;
    }

    public record ArchiveOutcome(
            Set<BatchBalanceDeductor.EventCharge> newlyInsertedCharges,
            List<BatchBalanceDeductor.EventCharge> pendingDeductCharges,
            List<BatchBalanceDeductor.EventCharge> inDoubtDeductingCharges,
            List<BillingEvent> conflictEvents
    ) {
        public static ArchiveOutcome empty() {
            return new ArchiveOutcome(
                    Collections.newSetFromMap(new IdentityHashMap<>()),
                    List.of(),
                    List.of(),
                    List.of()
            );
        }
    }

    public record ExistingEventRow(
            String eventId,
            String requestId,
            long tenantId,
            long costUnits,
            String status,
            String balanceEntityType,
            Long balanceEntityId
    ) {
        public ExistingEventRow(String eventId, String requestId, long tenantId, long costUnits, String status) {
            this(eventId, requestId, tenantId, costUnits, status, null, null);
        }
    }

    private record TargetPair(String type, long id) {
    }
}
