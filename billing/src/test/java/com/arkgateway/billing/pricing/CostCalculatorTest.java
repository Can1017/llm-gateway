package com.arkgateway.billing.pricing;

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

        long cost = calculator.computeCost("text-budget", 1L, price, snapshot);
        assertEquals(3150L, cost);
    }
}
