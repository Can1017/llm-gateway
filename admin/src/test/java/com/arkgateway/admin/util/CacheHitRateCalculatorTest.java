package com.arkgateway.admin.util;

import org.junit.jupiter.api.Test;

import java.math.BigDecimal;

import static org.junit.jupiter.api.Assertions.assertEquals;

class CacheHitRateCalculatorTest {

    @Test
    void computesHitPercentage() {
        assertEquals(new BigDecimal("72.3"), CacheHitRateCalculator.computeHitPct(3615000, 1385000, 0));
        assertEquals(new BigDecimal("0.0"), CacheHitRateCalculator.computeHitPct(0, 0, 0));
    }
}
