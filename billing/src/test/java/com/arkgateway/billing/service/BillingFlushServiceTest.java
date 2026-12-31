package com.arkgateway.billing.service;

import com.arkgateway.billing.domain.AggregateKey;
import com.arkgateway.billing.domain.BalanceTarget;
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
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.atomic.AtomicLong;
import java.util.function.Function;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class BillingFlushServiceTest {

    @Test
    void sameBatchUsesOnePricePerChannelButNextBatchReloads() {
        ModelPriceCache prices = mock(ModelPriceCache.class);
        when(prices.get("chat", 1L)).thenReturn(price1M2M(), null);
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.commit(anyList(), anyList(), any())).thenReturn(
                new BillingEventArchiveWriter.ArchiveOutcome(emptyIdentitySet(), List.of(), List.of(), List.of()));
        BillingFlushService service = new BillingFlushService(prices, new CostCalculator(),
                mock(BatchBalanceDeductor.class), committer, new BillingOffsetTracker());
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        acc.accumulate(event("a", "r1", 20, 5));
        acc.accumulate(event("b", "r2", 20, 5));
        service.flushSnapshot(Map.of(key, acc), List.of(), Map.of());
        verify(prices).get("chat", 1L);
        assertThrows(IllegalStateException.class, () -> service.flushSnapshot(Map.of(key, acc), List.of(), Map.of()));
    }

    @Test
    void buildsStableLedgerNoFromAggregateKeyAndEventIds() {
        AggregateKey key = new AggregateKey(10L, 20L, "text-budget", 3L, "2026-07-12T07");
        WindowAccumulator.AccumulatorSnapshot first = snapshot(Set.of("evt-2", "evt-1"));
        WindowAccumulator.AccumulatorSnapshot replay = snapshot(Set.of("evt-1", "evt-2"));

        String ledgerNo = BillingFlushService.buildLedgerNo(key, first);
        String replayLedgerNo = BillingFlushService.buildLedgerNo(key, replay);

        assertEquals(ledgerNo, replayLedgerNo);
        assertTrue(ledgerNo.startsWith("AGG-"));
        assertTrue(ledgerNo.length() <= 64);
    }

    @Test
    void changesLedgerNoWhenEventSetChanges() {
        AggregateKey key = new AggregateKey(10L, 20L, "text-budget", 3L, "2026-07-12T07");

        String first = BillingFlushService.buildLedgerNo(key, snapshot(Set.of("evt-1")));
        String second = BillingFlushService.buildLedgerNo(key, snapshot(Set.of("evt-1", "evt-2")));

        assertNotEquals(first, second);
    }

    @Test
    void missingPriceThrowsWithoutDeductOrOffsetCommit() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(null);
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        BillingOffsetTracker offsets = mock(BillingOffsetTracker.class);

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, offsets
        );
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        BillingEvent ev = event("evt-1", "req-1", 20, 5);
        acc.accumulate(ev);

        Map<AggregateKey, WindowAccumulator> snap = Map.of(key, acc);
        Map<TopicPartition, Long> off = Map.of(new TopicPartition("ark.billing.events", 0), 1L);

        assertThrows(IllegalStateException.class, () -> service.flushSnapshot(snap, List.of(ev), off));
        verify(committer, never()).commit(anyList(), anyList(), any());
        verify(deductor, never()).deductEvents(anyList());
        verify(offsets, never()).requestCommit(any());
    }

    @Test
    void missingPriceFieldThrowsInsteadOfZeroBilling() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(new ModelPriceSnapshot(
                1L, "chat", 1L, null, 0L, 0L, 2_000_000L, "CNY", 1
        ));
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        BillingOffsetTracker offsets = mock(BillingOffsetTracker.class);

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, offsets
        );
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        BillingEvent ev = event("evt-1", "req-1", 20, 5);
        acc.accumulate(ev);

        assertThrows(IllegalStateException.class, () ->
                service.flushSnapshot(Map.of(key, acc), List.of(ev), Map.of()));
        verify(committer, never()).commit(anyList(), anyList(), any());
        verify(deductor, never()).deductEvents(anyList());
        verify(offsets, never()).requestCommit(any());
    }

    @Test
    void auditLogFailureThrowsAndDoesNotRequestOffsetCommit() {
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.commit(anyList(), anyList(), any()))
                .thenThrow(new IllegalStateException("request_log write failed"));
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        BillingOffsetTracker offsets = mock(BillingOffsetTracker.class);

        BillingFlushService service = new BillingFlushService(
                mock(ModelPriceCache.class), new CostCalculator(), deductor, committer, offsets
        );
        BillingEvent pending = new BillingEvent(
                "evt-pend", "req-pend", "tr-pend", 1L, 1L, "sk...", null, "TENANT", 1L,
                "llama.cpp", "chat", 20, 5, 25, 0, 0, 0, true, false, 200, null, 10L, 20L, 0L,
                1_700_000_000_000L, "unknown", "stream_interrupted", "pending_reconcile", false, false
        );
        Map<TopicPartition, Long> off = Map.of(new TopicPartition("ark.billing.events", 0), 11L);

        assertThrows(IllegalStateException.class, () ->
                service.flushSnapshot(Map.of(), List.of(pending), off));
        verify(deductor, never()).deductEvents(anyList());
        verify(offsets, never()).requestCommit(any());
    }

    @Test
    void reusedRequestIdConflictSkipsRedisDeduct() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(price1M2M());
        BillingEvent e2 = event("evt-r2", "req-shared", 20, 5);
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.commit(anyList(), anyList(), any())).thenReturn(
                new BillingEventArchiveWriter.ArchiveOutcome(
                        emptyIdentitySet(), List.of(), List.of(), List.of(e2)
                )
        );
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        BillingOffsetTracker offsets = mock(BillingOffsetTracker.class);

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, offsets
        );
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        acc.accumulate(e2);
        Map<TopicPartition, Long> off = Map.of(new TopicPartition("ark.billing.events", 0), 2L);

        service.flushSnapshot(Map.of(key, acc), List.of(e2), off);

        verify(deductor, never()).deductEvents(anyList());
        verify(committer, never()).markEventsConsumed(anyList());
        verify(offsets).requestCommit(off);
    }

    @Test
    void alreadyConsumedEventSkipsRedisEvenIfRedisKeyExpired() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(price1M2M());
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.commit(anyList(), anyList(), any())).thenReturn(
                BillingEventArchiveWriter.ArchiveOutcome.empty()
        );
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        BillingOffsetTracker offsets = mock(BillingOffsetTracker.class);

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, offsets
        );
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        BillingEvent ev = event("evt-ttl", "req-ttl", 20, 5);
        acc.accumulate(ev);

        service.flushSnapshot(Map.of(key, acc), List.of(ev), Map.of());

        verify(deductor, never()).deductEvents(anyList());
        verify(committer, never()).markEventsConsumed(anyList());
    }

    @Test
    void pendingDeductRecoveryReusesLockedCostAfterPriceChange() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(new ModelPriceSnapshot(
                1L, "chat", 1L, 2_000_000L, 0L, 0L, 2_000_000L, "CNY", 1
        ));
        BillingEvent ev = event("evt-1", "req-1", 20, 5);
        BatchBalanceDeductor.EventCharge lockedCharge = new BatchBalanceDeductor.EventCharge(
                ev, new BalanceTarget("tenant", 1L), 30L
        );
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.commit(anyList(), anyList(), any())).thenReturn(
                new BillingEventArchiveWriter.ArchiveOutcome(
                        emptyIdentitySet(), List.of(lockedCharge), List.of(), List.of()
                )
        );

        List<Long> deductedAmounts = new ArrayList<>();
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        when(deductor.deductEvents(anyList())).thenAnswer(inv -> {
            List<BatchBalanceDeductor.EventCharge> charges = inv.getArgument(0);
            charges.forEach(c -> deductedAmounts.add(c.costUnits()));
            return List.of(new BatchBalanceDeductor.DeductResult("evt-1", 1, 970L));
        });

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, new BillingOffsetTracker()
        );
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        acc.accumulate(ev);

        service.flushSnapshot(Map.of(key, acc), List.of(ev), Map.of());

        assertEquals(List.of(30L), deductedAmounts);
        verify(committer).markEventsDeducting(List.of("evt-1"));
        verify(committer).markEventsConsumed(List.of("evt-1"));
    }

    @Test
    void inDoubtDeductingWithLiveProofMarksConsumedWithoutReDeduct() {
        BillingEvent ev = event("evt-live", "req-live", 20, 5);
        BatchBalanceDeductor.EventCharge locked = new BatchBalanceDeductor.EventCharge(
                ev, new BalanceTarget("tenant", 1L), 30L
        );
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.findExisting(anyList())).thenReturn(Map.of(
                "evt-live", new BillingEventArchiveWriter.ExistingEventRow("evt-live", "1:req-live", 1L, 30L, "DEDUCTING")
        ));
        when(committer.commit(anyList(), anyList(), any())).thenReturn(
                new BillingEventArchiveWriter.ArchiveOutcome(emptyIdentitySet(), List.of(), List.of(locked), List.of())
        );
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        when(deductor.getDeductProof("evt-live")).thenReturn("tenant:1:30");

        BillingFlushService service = new BillingFlushService(
                mock(ModelPriceCache.class), new CostCalculator(), deductor, committer, new BillingOffsetTracker()
        );
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        acc.accumulate(ev);

        service.flushSnapshot(Map.of(key, acc), List.of(ev), Map.of());

        verify(deductor, never()).deductEvents(anyList());
        verify(committer).markEventsConsumed(List.of("evt-live"));
        verify(committer).markEventsReconcileRequired(Map.of());
    }

    @Test
    void inDoubtDeductingWithExpiredProofMarksReconcileRequiredWithoutReDeduct() {
        BillingEvent ev = event("evt-stale", "req-stale", 20, 5);
        BatchBalanceDeductor.EventCharge locked = new BatchBalanceDeductor.EventCharge(
                ev, new BalanceTarget("tenant", 1L), 30L
        );
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.findExisting(anyList())).thenReturn(Map.of(
                "evt-stale", new BillingEventArchiveWriter.ExistingEventRow("evt-stale", "1:req-stale", 1L, 30L, "DEDUCTING")
        ));
        when(committer.commit(anyList(), anyList(), any())).thenReturn(
                new BillingEventArchiveWriter.ArchiveOutcome(emptyIdentitySet(), List.of(), List.of(locked), List.of())
        );
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        when(deductor.getDeductProof("evt-stale")).thenReturn(null);

        BillingFlushService service = new BillingFlushService(
                mock(ModelPriceCache.class), new CostCalculator(), deductor, committer, new BillingOffsetTracker()
        );
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        acc.accumulate(ev);

        service.flushSnapshot(Map.of(key, acc), List.of(ev), Map.of());

        verify(deductor, never()).deductEvents(anyList());
        verify(committer).markEventsConsumed(List.of());
        verify(committer).markEventsReconcileRequired(Map.of("evt-stale", "deduct_in_doubt:redis_proof_missing"));
    }

    @Test
    void lockedExistingEventResumesWhenLivePriceMissing() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(null);
        BillingEvent ev = event("evt-locked", "req-locked", 20, 5);
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.findExisting(anyList())).thenReturn(Map.of(
                "evt-locked", new BillingEventArchiveWriter.ExistingEventRow("evt-locked", "1:req-locked", 1L, 30L, "PENDING_DEDUCT")
        ));
        when(committer.commit(anyList(), anyList(), any())).thenAnswer(inv -> {
            List<BatchBalanceDeductor.EventCharge> charges = inv.getArgument(1);
            return new BillingEventArchiveWriter.ArchiveOutcome(emptyIdentitySet(), charges, List.of(), List.of());
        });
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        when(deductor.deductEvents(anyList())).thenReturn(List.of(new BatchBalanceDeductor.DeductResult("evt-locked", 1, 970L)));

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, new BillingOffsetTracker()
        );
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        acc.accumulate(ev);

        service.flushSnapshot(Map.of(key, acc), List.of(ev), Map.of());

        verify(priceCache, never()).get(any(), any(Long.class));
        verify(committer).markEventsConsumed(List.of("evt-locked"));
    }

    @Test
    void mixedUsersInSameAggregateKeyDeductSeparateBalances() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(price1M2M());
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        List<BatchRow> writtenRows = new ArrayList<>();
        when(committer.commit(anyList(), anyList(), any())).thenAnswer(inv -> {
            List<BatchBalanceDeductor.EventCharge> charges = inv.getArgument(1);
            Function<Set<BatchBalanceDeductor.EventCharge>, List<BatchRow>> builder = inv.getArgument(2);
            Set<BatchBalanceDeductor.EventCharge> inserted = emptyIdentitySet();
            inserted.addAll(charges);
            writtenRows.addAll(builder.apply(inserted));
            return new BillingEventArchiveWriter.ArchiveOutcome(inserted, charges, List.of(), List.of());
        });
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        when(deductor.deductEvents(anyList())).thenAnswer(inv -> {
            List<BatchBalanceDeductor.EventCharge> charges = inv.getArgument(0);
            return charges.stream()
                    .map(c -> new BatchBalanceDeductor.DeductResult(c.event().eventId(), 1, 900L))
                    .toList();
        });

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, new BillingOffsetTracker()
        );
        BillingEvent u1 = userEvent("evt-u1", "req-u1", 501L, 20, 5);   // 30
        BillingEvent u2 = userEvent("evt-u2", "req-u2", 502L, 30, 10);  // 50
        AggregateKey key = new AggregateKey(306L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        acc.accumulate(u1);
        acc.accumulate(u2);

        service.flushSnapshot(Map.of(key, acc), List.of(u1, u2), Map.of());

        assertEquals(2, writtenRows.size());
        Map<Long, Long> byUser = new HashMap<>();
        writtenRows.forEach(r -> byUser.put(r.balanceTarget().entityId(), r.costUnits()));
        assertEquals(Map.of(501L, 30L, 502L, 50L), byUser);
    }

    @Test
    void sameEventIdDifferentTenantsWritesSingleLedgerRow() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(price1M2M());
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        List<BatchRow> writtenRows = new ArrayList<>();
        when(committer.commit(anyList(), anyList(), any())).thenAnswer(inv -> {
            List<BatchBalanceDeductor.EventCharge> charges = inv.getArgument(1);
            Function<Set<BatchBalanceDeductor.EventCharge>, List<BatchRow>> builder = inv.getArgument(2);
            Set<BatchBalanceDeductor.EventCharge> inserted = emptyIdentitySet();
            inserted.add(charges.get(0));
            writtenRows.addAll(builder.apply(inserted));
            return new BillingEventArchiveWriter.ArchiveOutcome(
                    inserted, List.of(charges.get(0)), List.of(), List.of(charges.get(1).event())
            );
        });
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        when(deductor.deductEvents(anyList()))
                .thenReturn(List.of(new BatchBalanceDeductor.DeductResult("dup", 1, 970L)));

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, new BillingOffsetTracker()
        );
        BillingEvent t1 = tenantEvent("dup", "req-dup", 307L, 1L, "tr-1");
        BillingEvent t2 = tenantEvent("dup", "req-dup", 308L, 2L, "tr-2");
        AggregateKey k1 = new AggregateKey(307L, 1L, "chat", 1L, "2026-12-27T10");
        AggregateKey k2 = new AggregateKey(308L, 2L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator a1 = new WindowAccumulator();
        a1.accumulate(t1);
        WindowAccumulator a2 = new WindowAccumulator();
        a2.accumulate(t2);

        Map<AggregateKey, WindowAccumulator> snap = new HashMap<>();
        snap.put(k1, a1);
        snap.put(k2, a2);
        service.flushSnapshot(snap, List.of(t1, t2), Map.of());

        assertEquals(1, writtenRows.size());
        assertEquals(30L, writtenRows.get(0).costUnits());
    }

    @Test
    void shortRedisDeductReplyThrowsWithoutMarkingConsumed() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(price1M2M());
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.commit(anyList(), anyList(), any())).thenAnswer(inv -> {
            List<BatchBalanceDeductor.EventCharge> charges = inv.getArgument(1);
            Set<BatchBalanceDeductor.EventCharge> inserted = emptyIdentitySet();
            inserted.addAll(charges);
            return new BillingEventArchiveWriter.ArchiveOutcome(inserted, charges, List.of(), List.of());
        });
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        when(deductor.deductEvents(anyList())).thenReturn(List.of()); // short reply!

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, new BillingOffsetTracker()
        );
        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        WindowAccumulator acc = new WindowAccumulator();
        BillingEvent ev = event("evt-short", "req-short", 20, 5);
        acc.accumulate(ev);

        assertThrows(IllegalStateException.class, () ->
                service.flushSnapshot(Map.of(key, acc), List.of(ev), Map.of()));
        verify(committer, never()).markEventsConsumed(anyList());
    }

    @Test
    void strictDeductResultRejectsOutOfRangeOrNonNumericReply() {
        org.springframework.data.redis.core.StringRedisTemplate redis =
                mock(org.springframework.data.redis.core.StringRedisTemplate.class);
        BatchBalanceDeductor deductor = new BatchBalanceDeductor(
                redis,
                new org.springframework.data.redis.core.script.DefaultRedisScript<>()
        );
        BillingEvent ev = event("evt-bad-lua", "req-bad-lua", 20, 5);
        List<BatchBalanceDeductor.EventCharge> charges = List.of(
                new BatchBalanceDeductor.EventCharge(ev, new BalanceTarget("tenant", 1L), 30L)
        );
        when(redis.execute(any(), anyList(), any(Object[].class)))
                .thenReturn(List.of(2L, 970L));
        assertThrows(IllegalStateException.class, () -> deductor.deductEvents(charges));
        when(redis.execute(any(), anyList(), any(Object[].class)))
                .thenReturn(List.of("oops", 970L));
        assertThrows(IllegalStateException.class, () -> deductor.deductEvents(charges));
    }

    @Test
    void rebatchReplayAfterCrashDeductsAndLedgersEachEventOnce() {
        ModelPriceCache priceCache = mock(ModelPriceCache.class);
        when(priceCache.get("chat", 1L)).thenReturn(price1M2M());

        Map<String, String> redisProof = new HashMap<>();
        AtomicLong redisDeducted = new AtomicLong();
        BatchBalanceDeductor deductor = mock(BatchBalanceDeductor.class);
        when(deductor.deductEvents(anyList())).thenAnswer(inv -> {
            List<BatchBalanceDeductor.EventCharge> charges = inv.getArgument(0);
            return charges.stream().map(c -> {
                String id = c.event().eventId();
                if (!redisProof.containsKey(id)) {
                    redisProof.put(id, c.expectedProof());
                    redisDeducted.addAndGet(c.costUnits());
                    return new BatchBalanceDeductor.DeductResult(id, 1, 1000 - redisDeducted.get());
                }
                return new BatchBalanceDeductor.DeductResult(id, 0, 1000 - redisDeducted.get());
            }).toList();
        });

        Map<String, Long> mysqlCost = new HashMap<>();
        Map<String, String> mysqlStatus = new HashMap<>();
        AtomicLong ledgerSum = new AtomicLong();
        BillingMySqlCommitter committer = mock(BillingMySqlCommitter.class);
        when(committer.commit(anyList(), anyList(), any())).thenAnswer(inv -> {
            List<BatchBalanceDeductor.EventCharge> charges = inv.getArgument(1);
            Function<Set<BatchBalanceDeductor.EventCharge>, List<BatchRow>> builder = inv.getArgument(2);
            Set<BatchBalanceDeductor.EventCharge> newlyInserted = emptyIdentitySet();
            List<BatchBalanceDeductor.EventCharge> pendingDeduct = new ArrayList<>();
            for (BatchBalanceDeductor.EventCharge c : charges) {
                String id = c.event().eventId();
                if (!mysqlCost.containsKey(id)) {
                    mysqlCost.put(id, c.costUnits());
                    mysqlStatus.put(id, "PENDING_DEDUCT");
                    newlyInserted.add(c);
                    pendingDeduct.add(c);
                } else if ("PENDING_DEDUCT".equals(mysqlStatus.get(id))) {
                    pendingDeduct.add(new BatchBalanceDeductor.EventCharge(
                            c.event(), c.balanceTarget(), mysqlCost.get(id)
                    ));
                }
            }
            if (!newlyInserted.isEmpty()) {
                for (BatchRow row : builder.apply(newlyInserted)) {
                    ledgerSum.addAndGet(row.costUnits());
                }
            }
            return new BillingEventArchiveWriter.ArchiveOutcome(newlyInserted, pendingDeduct, List.of(), List.of());
        });

        BillingFlushService service = new BillingFlushService(
                priceCache, new CostCalculator(), deductor, committer, new BillingOffsetTracker()
        );

        AggregateKey key = new AggregateKey(1L, 1L, "chat", 1L, "2026-12-27T10");
        BillingEvent a = event("evt-a", "req-a", 20, 5); // 30
        BillingEvent b = event("evt-b", "req-b", 30, 10); // 50
        BillingEvent c = event("evt-c", "req-c", 40, 5); // 50

        WindowAccumulator acc1 = new WindowAccumulator();
        acc1.accumulate(a);
        acc1.accumulate(b);
        service.flushSnapshot(Map.of(key, acc1), List.of(a, b), Map.of());

        WindowAccumulator acc2 = new WindowAccumulator();
        acc2.accumulate(a);
        acc2.accumulate(b);
        acc2.accumulate(c);
        service.flushSnapshot(Map.of(key, acc2), List.of(a, b, c), Map.of());

        assertEquals(130L, redisDeducted.get());
        assertEquals(130L, ledgerSum.get());
        assertEquals(Set.of("evt-a", "evt-b", "evt-c"), mysqlCost.keySet());
    }

    private ModelPriceSnapshot price1M2M() {
        return new ModelPriceSnapshot(1L, "chat", 1L, 1_000_000L, 0L, 0L, 2_000_000L, "CNY", 1);
    }

    private Set<BatchBalanceDeductor.EventCharge> emptyIdentitySet() {
        return Collections.newSetFromMap(new IdentityHashMap<>());
    }

    private BillingEvent event(String eventId, String reqId, int prompt, int completion) {
        return new BillingEvent(
                eventId, reqId, "trace-" + reqId, 1L, 1L, "sk...", null, "TENANT", 1L,
                "llama.cpp", "chat", prompt, completion, prompt + completion,
                0, 0, 0, true, false, 200, null, 10L, 20L, 0L, 1_700_000_000_000L,
                "known", "provider_reported", "ready_for_billing", true, true
        );
    }

    private BillingEvent tenantEvent(String eventId, String reqId, long tenantId, long keyId, String traceId) {
        return new BillingEvent(
                eventId, reqId, traceId, tenantId, keyId, "sk...", null, "TENANT", 1L,
                "llama.cpp", "chat", 20, 5, 25,
                0, 0, 0, true, false, 200, null, 10L, 20L, 0L, 1_700_000_000_000L,
                "known", "provider_reported", "ready_for_billing", true, true
        );
    }

    private BillingEvent userEvent(String eventId, String reqId, long userId, int prompt, int completion) {
        return new BillingEvent(
                eventId, reqId, "trace-" + reqId, 306L, 1L, "sk...", userId, "USER", 1L,
                "llama.cpp", "chat", prompt, completion, prompt + completion,
                0, 0, 0, true, false, 200, null, 10L, 20L, 0L, 1_700_000_000_000L,
                "known", "provider_reported", "ready_for_billing", true, true
        );
    }

    private WindowAccumulator.AccumulatorSnapshot snapshot(Set<String> eventIds) {
        return new WindowAccumulator.AccumulatorSnapshot(
                10L, 20L, 0L, 30L, eventIds.size(), eventIds, "TENANT", null
        );
    }
}
