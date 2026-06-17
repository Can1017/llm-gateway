package com.arkgateway.admin.dto.balance;

import java.time.LocalDateTime;

public record BalanceResponse(
        String entityType,
        Long entityId,
        Long balanceUnits,
        Long frozenUnits,
        String currency,
        LocalDateTime updatedAt
) {
}
