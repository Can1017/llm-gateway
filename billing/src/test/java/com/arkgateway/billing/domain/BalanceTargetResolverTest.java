package com.arkgateway.billing.domain;

import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;

class BalanceTargetResolverTest {

    @Test
    void resolvesTenantScope() {
        AggregateKey key = new AggregateKey(10L, 20L, "text-budget", 1L, "2026-07-06T14");
        WindowAccumulator.AccumulatorSnapshot snapshot = new WindowAccumulator.AccumulatorSnapshot(
                0, 0, 0, 0, 1, java.util.Set.of("evt-1"), "TENANT", null
        );

        BalanceTarget target = BalanceTargetResolver.resolve(key, snapshot);
        assertEquals("tenant", target.entityType());
        assertEquals(10L, target.entityId());
    }

    @Test
    void resolvesUserScope() {
        AggregateKey key = new AggregateKey(10L, 20L, "text-budget", 1L, "2026-07-06T14");
        WindowAccumulator.AccumulatorSnapshot snapshot = new WindowAccumulator.AccumulatorSnapshot(
                0, 0, 0, 0, 1, java.util.Set.of("evt-1"), "USER", 99L
        );

        BalanceTarget target = BalanceTargetResolver.resolve(key, snapshot);
        assertEquals("user", target.entityType());
        assertEquals(99L, target.entityId());
    }
}
