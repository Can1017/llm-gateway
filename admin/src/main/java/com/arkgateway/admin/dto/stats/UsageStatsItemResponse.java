package com.arkgateway.admin.dto.stats;

import java.math.BigDecimal;

public record UsageStatsItemResponse(
        String dimensionKey,
        String dimensionLabel,
        long totalTokens,
        long costUnits,
        BigDecimal costCny,
        long requests
) {
}
