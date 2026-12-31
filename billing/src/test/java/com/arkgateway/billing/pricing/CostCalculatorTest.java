package com.arkgateway.billing.pricing;

import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.domain.ModelPriceSnapshot;
import com.arkgateway.billing.domain.WindowAccumulator;
import org.junit.jupiter.api.Test;

import java.util.Set;

import static org.junit.jupiter.api.Assertions.assertEquals;

class CostCalculatorTest {

    private final CostCalculator calculator = new CostCalculator();

    @Test
    void computesFourTierCost() {
        ModelPriceSnapshot price = new ModelPriceSnapshot(
                1L,
                "text-budget",
                1L,
                1_000_000L,
                200_000L,
                1_500_000L,
                2_000_000L,
                "CNY",
                1
        );
        WindowAccumulator.AccumulatorSnapshot snapshot = new WindowAccumulator.AccumulatorSnapshot(
                1_000_000L,
                2_000_000L,
                500_000L,
                100_000L,
                3L,
                Set.of("evt-1"),
                "TENANT",
                null
        );

        // Upstream repo had a 1000x unit typo (3150L) in the original test; exact arithmetic:
        // 1M*0.2 + 2M*1.0 + 0.5M*1.5 + 0.1M*2.0 = 200_000 + 2_000_000 + 750_000 + 200_000 = 3_150_000.
        long cost = calculator.computeCost("text-budget", 1L, price, snapshot);
        assertEquals(3_150_000L, cost);
    }

    @Test
    void computesEventCostForUnsplitPromptTokens() {
        ModelPriceSnapshot price = new ModelPriceSnapshot(
                1L, "chat", 1L,
                1_000_000L, 0L, 0L, 2_000_000L, "CNY", 1
        );
        BillingEvent event = new BillingEvent(
                "evt-unsplit", "req-1", "trace-1", 1L, 1L, "sk...", null, "TENANT", 1L,
                "llama.cpp", "chat", 20, 5, 25, 0, 0, 0,
                true, false, 200, null, 10L, 20L, 0L, 1_700_000_000_000L,
                "known", "provider_reported", "ready_for_billing", true
        );
        // 20 * 1 + 5 * 2 = 30
        assertEquals(30L, calculator.computeEventCost("chat", 1L, price, event));
    }

    @Test
    void avoidsIntermediateLongOverflowAndRejectsUnrepresentableCosts() {
        ModelPriceSnapshot price = new ModelPriceSnapshot(
                1L, "chat", 1L, 10_000_000_000L, 0L, 0L, 0L, "CNY", 1);
        WindowAccumulator.AccumulatorSnapshot snapshot = new WindowAccumulator.AccumulatorSnapshot(
                0L, 1_000_000_000L, 0L, 0L, 1L, Set.of("evt-1"), "TENANT", null);
        assertEquals(10_000_000_000_000L, calculator.computeCost("chat", 1L, price, snapshot));

        ModelPriceSnapshot tooLarge = new ModelPriceSnapshot(
                1L, "chat", 1L, Long.MAX_VALUE, 0L, 0L, 0L, "CNY", 1);
        org.junit.jupiter.api.Assertions.assertThrows(ArithmeticException.class,
                () -> calculator.computeCost("chat", 1L, tooLarge, snapshot));
    }
}
