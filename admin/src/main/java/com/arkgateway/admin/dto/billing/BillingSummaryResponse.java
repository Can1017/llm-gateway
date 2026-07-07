package com.arkgateway.admin.dto.billing;

import java.math.BigDecimal;
import java.util.List;

public record BillingSummaryResponse(
        BigDecimal totalCostCny,
        long totalTokens,
        long totalRequests,
        long activeKeys,
        List<BillingSummaryModelItem> topModels,
        List<BillingSummaryUserItem> topUsers,
        List<BillingSummaryDailyTrendItem> dailyCostTrend
) {
    public record BillingSummaryModelItem(
            String modelName,
            BigDecimal costCny,
            double sharePct
    ) {
    }

    public record BillingSummaryUserItem(
            Long userId,
            String displayName,
            BigDecimal costCny,
            double sharePct
    ) {
    }

    public record BillingSummaryDailyTrendItem(
            String date,
            BigDecimal costCny,
            long tokens
    ) {
    }
}
