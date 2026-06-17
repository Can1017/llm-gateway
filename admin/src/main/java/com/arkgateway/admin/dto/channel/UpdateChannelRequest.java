package com.arkgateway.admin.dto.channel;

import com.arkgateway.admin.enums.EntityStatus;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.Positive;

public record UpdateChannelRequest(
        String name,
        String provider,
        String baseUrl,
        @Positive Integer weight,
        @Min(0) Integer priority,
        @Positive Integer firstChunkTimeoutMs,
        @Positive Integer connectTimeoutMs,
        @Positive Integer readTimeoutMs,
        String healthCheckPath,
        EntityStatus status
) {
}
