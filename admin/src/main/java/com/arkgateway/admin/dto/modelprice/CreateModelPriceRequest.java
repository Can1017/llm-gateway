package com.arkgateway.admin.dto.modelprice;

import com.arkgateway.admin.enums.EntityStatus;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;

public record CreateModelPriceRequest(
        @NotBlank String modelName,
        @NotNull @Min(0) Long promptPricePer1m,
        @NotNull @Min(0) Long completionPricePer1m,
        String currency,
        EntityStatus status
) {
}
