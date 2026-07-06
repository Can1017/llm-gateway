package com.arkgateway.admin.dto.capability;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Positive;

public record CapabilityChannelRouteRequest(
        Long mappingId,
        @NotNull Long channelId,
        @NotBlank String upstreamModelName,
        @Positive Integer weight
) {
}
