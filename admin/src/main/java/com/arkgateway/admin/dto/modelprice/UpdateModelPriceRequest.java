package com.arkgateway.admin.dto.modelprice;

import com.arkgateway.admin.enums.EntityStatus;
import jakarta.validation.constraints.Min;

public record UpdateModelPriceRequest(
        String modelName,
        @Min(0) Long promptPricePer1m,
        @Min(0) Long completionPricePer1m,
        String currency,
        EntityStatus status
) {
}
