package com.arkgateway.admin.dto.modelprice;

import java.time.LocalDateTime;

public record ModelPriceResponse(
        Long id,
        String modelName,
        Long promptPricePer1m,
        Long completionPricePer1m,
        String currency,
        Integer status,
        LocalDateTime createdAt,
        LocalDateTime updatedAt
) {
}
