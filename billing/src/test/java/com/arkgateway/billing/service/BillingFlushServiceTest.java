package com.arkgateway.billing.service;

import com.arkgateway.billing.domain.AggregateKey;
import com.arkgateway.billing.domain.WindowAccumulator;
import org.junit.jupiter.api.Test;

import java.util.Set;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

class BillingFlushServiceTest {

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

    private WindowAccumulator.AccumulatorSnapshot snapshot(Set<String> eventIds) {
        return new WindowAccumulator.AccumulatorSnapshot(
                10L,
                20L,
                0L,
                30L,
                eventIds.size(),
                eventIds,
                "TENANT",
                null
        );
    }
}
