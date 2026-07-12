package com.arkgateway.billing.domain;

import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

class WindowAccumulatorTest {

    @Test
    void deduplicatesByEventId() {
        WindowAccumulator accumulator = new WindowAccumulator();
        BillingEvent event = sampleEvent("evt-1", 100, 20, 10, 5);

        assertTrue(accumulator.accumulate(event));
        assertFalse(accumulator.accumulate(event));

        WindowAccumulator.AccumulatorSnapshot snapshot = accumulator.snapshotAndReset();
        assertEquals(1, snapshot.requestCount());
        assertEquals(100, snapshot.completionTokens());
        assertEquals(20, snapshot.promptCacheHitTokens());
        assertEquals(10, snapshot.promptCacheMissTokens());
        assertEquals(5, snapshot.promptCacheWriteTokens());
    }

    @Test
    void snapshotDoesNotResetAccumulator() {
        WindowAccumulator accumulator = new WindowAccumulator();
        accumulator.accumulate(sampleEvent("evt-1", 100, 20, 10, 5));

        WindowAccumulator.AccumulatorSnapshot snapshot = accumulator.snapshot();
        WindowAccumulator.AccumulatorSnapshot afterSnapshot = accumulator.snapshot();

        assertEquals(1, snapshot.requestCount());
        assertEquals(1, afterSnapshot.requestCount());
        assertEquals(100, afterSnapshot.completionTokens());
    }

    @Test
    void mergesFailedSnapshotBackIntoAccumulator() {
        WindowAccumulator current = new WindowAccumulator();
        current.accumulate(sampleEvent("evt-current", 100, 20, 10, 5));

        WindowAccumulator failed = new WindowAccumulator();
        failed.accumulate(sampleEvent("evt-failed", 50, 6, 7, 8));

        current.mergeSnapshot(failed.snapshot());
        WindowAccumulator.AccumulatorSnapshot merged = current.snapshot();

        assertEquals(2, merged.requestCount());
        assertEquals(150, merged.completionTokens());
        assertEquals(26, merged.promptCacheHitTokens());
        assertEquals(17, merged.promptCacheMissTokens());
        assertEquals(13, merged.promptCacheWriteTokens());
        assertTrue(merged.eventIds().contains("evt-current"));
        assertTrue(merged.eventIds().contains("evt-failed"));
    }

    private BillingEvent sampleEvent(
            String eventId,
            int completionTokens,
            int hit,
            int miss,
            int write
    ) {
        return new BillingEvent(
                eventId,
                "req-1",
                "trace-1",
                1L,
                2L,
                "sk-test...",
                null,
                "TENANT",
                3L,
                "deepseek",
                "text-budget",
                hit + miss + write,
                completionTokens,
                hit + miss + write + completionTokens,
                hit,
                miss,
                write,
                true,
                false,
                200,
                null,
                120L,
                450L,
                0L,
                1_700_000_000_000L
        );
    }
}
