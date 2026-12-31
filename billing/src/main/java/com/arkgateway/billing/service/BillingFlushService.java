package com.arkgateway.billing.service;

import com.arkgateway.billing.domain.AggregateKey;
import com.arkgateway.billing.domain.BalanceTarget;
import com.arkgateway.billing.domain.BalanceTargetResolver;
import com.arkgateway.billing.domain.BatchRow;
import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.domain.ModelPriceSnapshot;
import com.arkgateway.billing.domain.WindowAccumulator;
import com.arkgateway.billing.kafka.BillingOffsetTracker;
import com.arkgateway.billing.persistence.BillingEventArchiveWriter;
import com.arkgateway.billing.persistence.BillingMySqlCommitter;
import com.arkgateway.billing.pricing.CostCalculator;
import com.arkgateway.billing.pricing.ModelPriceCache;
import com.arkgateway.billing.redis.BatchBalanceDeductor;
import org.apache.kafka.common.TopicPartition;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;

@Service
public class BillingFlushService {

    private static final Logger log = LoggerFactory.getLogger(BillingFlushService.class);

    private final ModelPriceCache modelPriceCache;
    private final CostCalculator costCalculator;
    private final BatchBalanceDeductor batchBalanceDeductor;
    private final BillingMySqlCommitter billingMySqlCommitter;
    private final BillingOffsetTracker billingOffsetTracker;

    @Value("${ark.billing.fault-inject.halt-before-deduct:false}")
    private boolean haltBeforeDeduct;

    @Value("${ark.billing.fault-inject.halt-after-deduct:false}")
    private boolean haltAfterDeduct;

    public BillingFlushService(
            ModelPriceCache modelPriceCache,
            CostCalculator costCalculator,
            BatchBalanceDeductor batchBalanceDeductor,
            BillingMySqlCommitter billingMySqlCommitter,
            BillingOffsetTracker billingOffsetTracker
    ) {
        this.modelPriceCache = modelPriceCache;
        this.costCalculator = costCalculator;
        this.batchBalanceDeductor = batchBalanceDeductor;
        this.billingMySqlCommitter = billingMySqlCommitter;
        this.billingOffsetTracker = billingOffsetTracker;
    }

    public void flushSnapshot(
            Map<AggregateKey, WindowAccumulator> snapshot,
            List<BillingEvent> requestLogEvents,
            Map<TopicPartition, Long> offsetsSnapshot
    ) {
        List<BillingEvent> allEvents = new ArrayList<>();
        for (WindowAccumulator accumulator : snapshot.values()) {
            allEvents.addAll(accumulator.snapshot().events());
        }

        // 1. Check already-archived events first so locked PENDING_DEDUCT / DEDUCTING / CONSUMED
        //    events never depend on live Redis prices to recover.
        Map<String, BillingEventArchiveWriter.ExistingEventRow> existingMap =
                allEvents.isEmpty() ? Map.of() : billingMySqlCommitter.findExisting(allEvents);

        Map<LedgerGroupKey, List<BatchBalanceDeductor.EventCharge>> groupMap = new LinkedHashMap<>();
        List<BatchBalanceDeductor.EventCharge> allCharges = new ArrayList<>();
        // A notification arriving mid-flush must not split the price for one model/channel.
        // Do not retain snapshots across flushes: Pub/Sub delivery is best effort.
        record PriceKey(String model, long channel) {}
        Map<PriceKey, ModelPriceSnapshot> batchPrices = new LinkedHashMap<>();

        for (Map.Entry<AggregateKey, WindowAccumulator> entry : snapshot.entrySet()) {
            AggregateKey key = entry.getKey();
            WindowAccumulator.AccumulatorSnapshot accSnapshot = entry.getValue().snapshot();
            if (accSnapshot.requestCount() <= 0) {
                continue;
            }
            for (BillingEvent event : accSnapshot.events()) {
                BalanceTarget balanceTarget = BalanceTargetResolver.resolve(event);
                BillingEventArchiveWriter.ExistingEventRow existing = lookupExisting(existingMap, event);
                long eventCost;
                if (existing != null) {
                    eventCost = existing.costUnits();
                } else {
                    ModelPriceSnapshot price = batchPrices.computeIfAbsent(
                            new PriceKey(key.modelName(), key.channelId()),
                            k -> modelPriceCache.get(k.model(), k.channel()));
                    if (price == null || !price.hasRequiredPrices()) {
                        throw new IllegalStateException(
                                "model price cache miss or incomplete model=" + key.modelName()
                                        + " channelId=" + key.channelId()
                        );
                    }
                    eventCost = costCalculator.computeEventCost(key.modelName(), key.channelId(), price, event);
                }
                BatchBalanceDeductor.EventCharge charge =
                        new BatchBalanceDeductor.EventCharge(event, balanceTarget, eventCost);
                groupMap.computeIfAbsent(new LedgerGroupKey(key, balanceTarget), ignored -> new ArrayList<>())
                        .add(charge);
                allCharges.add(charge);
            }
        }

        // 2. Single MySQL transaction: persist request_log, archive billing_event as PENDING_DEDUCT
        //    with locked cost_units, annotate conflicts, and insert billing_ledger by object identity.
        BillingEventArchiveWriter.ArchiveOutcome outcome = billingMySqlCommitter.commit(
                requestLogEvents,
                allCharges,
                newlyInserted -> buildLedgerRows(groupMap, newlyInserted)
        );
        log.info("billing mysql commit completed groups={} newlyInserted={} pendingDeduct={} inDoubt={} conflicts={}",
                groupMap.size(), outcome.newlyInsertedCharges().size(),
                outcome.pendingDeductCharges().size(), outcome.inDoubtDeductingCharges().size(),
                outcome.conflictEvents().size());

        // 3. Reconcile in-doubt DEDUCTING events against Redis proof WITHOUT auto re-deducting.
        if (!outcome.inDoubtDeductingCharges().isEmpty()) {
            List<String> verifiedConsumed = new ArrayList<>();
            Map<String, String> reconcileErrors = new LinkedHashMap<>();
            for (BatchBalanceDeductor.EventCharge charge : outcome.inDoubtDeductingCharges()) {
                String eventId = charge.event().eventId();
                String proof = batchBalanceDeductor.getDeductProof(eventId);
                if (charge.expectedProof().equals(proof)) {
                    verifiedConsumed.add(eventId);
                } else {
                    String reason = proof == null
                            ? "deduct_in_doubt:redis_proof_missing"
                            : "deduct_proof_mismatch:" + proof;
                    reconcileErrors.put(eventId, reason);
                }
            }
            billingMySqlCommitter.markEventsConsumed(verifiedConsumed);
            billingMySqlCommitter.markEventsReconcileRequired(reconcileErrors);
        }

        // 4. Transition PENDING_DEDUCT -> DEDUCTING, run Redis Lua, then mark CONSUMED / RECONCILE_REQUIRED.
        if (!outcome.pendingDeductCharges().isEmpty()) {
            if (haltBeforeDeduct) {
                log.error("FAULT INJECTION: halting JVM immediately after MySQL PENDING_DEDUCT commit and before DEDUCTING/Redis");
                Runtime.getRuntime().halt(99);
            }

            List<String> pendingIds = outcome.pendingDeductCharges().stream()
                    .map(charge -> charge.event().eventId())
                    .toList();
            billingMySqlCommitter.markEventsDeducting(pendingIds);

            List<BatchBalanceDeductor.DeductResult> deductResults =
                    batchBalanceDeductor.deductEvents(outcome.pendingDeductCharges());
            if (deductResults == null || deductResults.size() != outcome.pendingDeductCharges().size()) {
                throw new IllegalStateException("incomplete redis deduct results");
            }

            List<String> consumedIds = new ArrayList<>();
            Map<String, String> mismatchErrors = new LinkedHashMap<>();
            int appliedCount = 0;
            for (int i = 0; i < deductResults.size(); i++) {
                BatchBalanceDeductor.DeductResult result = deductResults.get(i);
                String eventId = outcome.pendingDeductCharges().get(i).event().eventId();
                if (result.applied()) {
                    appliedCount++;
                }
                if (result.verified()) {
                    consumedIds.add(eventId);
                } else {
                    mismatchErrors.put(eventId, "deduct_proof_mismatch_in_lua");
                }
            }
            log.info("redis event-level deduct completed total={} applied={} mismatches={}",
                    outcome.pendingDeductCharges().size(), appliedCount, mismatchErrors.size());

            if (haltAfterDeduct) {
                log.error("FAULT INJECTION: halting JVM immediately after Redis deduct while status is DEDUCTING");
                Runtime.getRuntime().halt(99);
            }

            billingMySqlCommitter.markEventsConsumed(consumedIds);
            billingMySqlCommitter.markEventsReconcileRequired(mismatchErrors);
        }

        // 5. Request Kafka offset commit only after MySQL + Redis state transitions complete.
        billingOffsetTracker.requestCommit(offsetsSnapshot);
    }

    private BillingEventArchiveWriter.ExistingEventRow lookupExisting(
            Map<String, BillingEventArchiveWriter.ExistingEventRow> existingMap,
            BillingEvent event
    ) {
        if (existingMap.isEmpty()) {
            return null;
        }
        BillingEventArchiveWriter.ExistingEventRow byEvent = existingMap.get(event.eventId());
        if (byEvent != null) {
            return byEvent;
        }
        return existingMap.get(BillingEventArchiveWriter.existingMapRequestKey(event));
    }

    private List<BatchRow> buildLedgerRows(
            Map<LedgerGroupKey, List<BatchBalanceDeductor.EventCharge>> groupMap,
            Set<BatchBalanceDeductor.EventCharge> newlyInserted
    ) {
        List<BatchRow> rows = new ArrayList<>();
        for (Map.Entry<LedgerGroupKey, List<BatchBalanceDeductor.EventCharge>> entry : groupMap.entrySet()) {
            LedgerGroupKey groupKey = entry.getKey();
            BalanceTarget target = groupKey.balanceTarget();
            long hit = 0, miss = 0, write = 0, completion = 0, totalCost = 0, count = 0;
            Set<String> eventIds = new HashSet<>();
            Long userId = "user".equalsIgnoreCase(target.entityType()) ? target.entityId() : null;
            String billingScope = target.entityType().toUpperCase();
            for (BatchBalanceDeductor.EventCharge charge : entry.getValue()) {
                if (!newlyInserted.contains(charge)) {
                    continue;
                }
                BillingEvent ev = charge.event();
                eventIds.add(ev.eventId());
                hit += Math.max(0, ev.promptCacheHitTokens());
                miss += ev.effectivePromptCacheMissTokens();
                write += Math.max(0, ev.promptCacheWriteTokens());
                completion += ev.safeCompletionTokens();
                totalCost = Math.addExact(totalCost, charge.costUnits());
                count++;
            }
            if (count == 0) {
                continue;
            }
            WindowAccumulator.AccumulatorSnapshot acc = new WindowAccumulator.AccumulatorSnapshot(
                    hit, miss, write, completion, count, eventIds, billingScope, userId
            );
            String ledgerNo = "user".equalsIgnoreCase(target.entityType())
                    ? buildLedgerNo(groupKey.aggregateKey(), acc, target)
                    : buildLedgerNo(groupKey.aggregateKey(), acc);
            rows.add(new BatchRow(groupKey.aggregateKey(), acc, target, totalCost, ledgerNo));
        }
        return rows;
    }

    static String buildLedgerNo(AggregateKey key, WindowAccumulator.AccumulatorSnapshot snapshot) {
        return buildLedgerNo(key, snapshot, null);
    }

    static String buildLedgerNo(
            AggregateKey key,
            WindowAccumulator.AccumulatorSnapshot snapshot,
            BalanceTarget userTarget
    ) {
        String base = String.join("|",
                String.valueOf(key.tenantId()),
                String.valueOf(key.apiKeyId()),
                nullToEmpty(key.modelName()),
                String.valueOf(key.channelId()),
                nullToEmpty(key.dateHour()),
                String.join(",", new TreeSet<>(snapshot.eventIds()))
        );
        String source = userTarget == null
                ? base
                : base + "|" + userTarget.entityType() + ":" + userTarget.entityId();

        try {
            byte[] digest = MessageDigest.getInstance("SHA-256")
                    .digest(source.getBytes(StandardCharsets.UTF_8));
            return "AGG-" + HexFormat.of().formatHex(digest).substring(0, 60);
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("SHA-256 algorithm is unavailable", ex);
        }
    }

    private static String nullToEmpty(String value) {
        return value == null ? "" : value;
    }

    private record LedgerGroupKey(AggregateKey aggregateKey, BalanceTarget balanceTarget) {
    }
}
