package com.arkgateway.admin.dto.modelmapping;

import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.enums.ModelType;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Positive;

public record CreateModelMappingRequest(
        Long tenantId,
        @NotBlank String gatewayModelName,
        ModelType modelType,
        @NotNull Long channelId,
        @NotBlank String upstreamModelName,
        @Positive Integer weight,
        @Min(0) @Max(100) Integer canaryPercent,
        EntityStatus status
) {
}
