package com.arkgateway.admin.util;

import java.math.BigDecimal;
import java.math.RoundingMode;

public final class CacheHitRateCalculator {

    private CacheHitRateCalculator() {
    }

    public static BigDecimal computeHitPct(long cacheHitTokens, long cacheMissTokens, long cacheWriteTokens) {
        long totalPrompt = cacheHitTokens + cacheMissTokens + cacheWriteTokens;
        if (totalPrompt <= 0) {
            return BigDecimal.ZERO.setScale(1, RoundingMode.HALF_UP);
        }
        return BigDecimal.valueOf(cacheHitTokens * 100.0 / totalPrompt)
                .setScale(1, RoundingMode.HALF_UP);
    }
}
