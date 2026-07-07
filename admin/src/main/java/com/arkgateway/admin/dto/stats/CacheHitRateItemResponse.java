package com.arkgateway.admin.dto.stats;

import java.math.BigDecimal;

public record CacheHitRateItemResponse(
        String dimensionKey,
        String dimensionLabel,
        BigDecimal cacheHitPct,
        long totalPromptTokens,
        long cacheHitTokens,
        long cacheMissTokens,
        long cacheWriteTokens
) {
}
