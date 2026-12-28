package com.arkgateway.billing.domain;

import com.arkgateway.billing.pricing.CostCalculator;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;

import static org.junit.jupiter.api.Assertions.*;

class BillingUsageBoundsTest {
    private final ObjectMapper mapper = new ObjectMapper();
    private final CostCalculator calculator = new CostCalculator();
    private final ModelPriceSnapshot price = new ModelPriceSnapshot(
            1L, "chat", 1L, 1_000_000L, 1_000_000L, 1_000_000L, 1_000_000L, "test", 1);

    @ParameterizedTest
    @CsvSource({
            "20, 5, 25, 21, 0, 0",
            "20, 5, 25, 16, 12, 0",
            "20, 5, 25, 10, 10, 1",
            "20, 5, 25, 2147483647, 2147483647, 2",
            "20, 5, 25, -1, 0, 0",
            "20, 5, 25, 0, -1, 0",
            "20, 5, 25, 0, 0, -1",
            "-1, 5, 5, 0, 0, 0",
            "20, -1, 20, 0, 0, 0",
            "20, 5, -1, 0, 0, 0",
            "20, 5, 0, 0, 0, 0",
            "20, 5, 30, 0, 0, 0",
            "20, 5, 23, 0, 0, 0"
    })
    void invalidBreakdownCannotBePricedEvenWhenMarkedReady(
            int prompt, int completion, int total, int hit, int miss, int write) throws Exception {
        var event = mapper.readValue("""
                {"promptTokens":%d,"completionTokens":%d,"totalTokens":%d,
                 "promptCacheHitTokens":%d,"promptCacheMissTokens":%d,"promptCacheWriteTokens":%d,
                 "usageStatus":"known","usageDetailComplete":true,
                 "billingState":"ready_for_billing","responseComplete":true}
                """.formatted(prompt, completion, total, hit, miss, write), BillingEvent.class);
        assertAll(
                () -> assertFalse(event.isBillable()),
                () -> assertThrows(IllegalArgumentException.class,
                        () -> calculator.computeEventCost("chat", 1, price, event)));
    }

    @Test
    void legacyEventsStillRequireConsistentCacheAndTotal() throws Exception {
        for (String fields : new String[]{
                "\"totalTokens\":25,\"promptCacheHitTokens\":21",
                "\"totalTokens\":25,\"promptCacheMissTokens\":20,\"promptCacheWriteTokens\":1",
                "\"totalTokens\":26"}) {
            var event = mapper.readValue("{\"promptTokens\":20,\"completionTokens\":5," + fields + "}", BillingEvent.class);
            assertFalse(event.isBillable(), fields);
        }
    }

    @Test
    void missingLegacyTotalCanBeDerivedButExplicitZeroCannotOverrideCounts() throws Exception {
        var legacy = mapper.readValue("""
                {"promptTokens":20,"completionTokens":5}
                """, BillingEvent.class);
        assertTrue(legacy.isBillable());
        assertEquals(25, legacy.totalTokens());
        var zero = mapper.readValue("""
                {"promptTokens":20,"completionTokens":5,"totalTokens":0}
                """, BillingEvent.class);
        assertFalse(zero.isBillable());
    }

    @Test
    void partialCacheBreakdownChargesOnlyRemainingPromptAtOrdinaryPrice() throws Exception {
        var event = mapper.readValue("""
                {"promptTokens":20,"completionTokens":5,"totalTokens":25,
                 "promptCacheHitTokens":8,"promptCacheMissTokens":2,"promptCacheWriteTokens":3}
                """, BillingEvent.class);
        assertTrue(event.isBillable());
        assertEquals(9, event.effectivePromptCacheMissTokens());
        assertEquals(25, calculator.computeEventCost("chat", 1, price, event));
    }
}
