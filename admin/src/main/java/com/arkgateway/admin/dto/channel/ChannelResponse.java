package com.arkgateway.admin.dto.channel;

import java.time.LocalDateTime;

public record ChannelResponse(
        Long id,
        String name,
        String provider,
        String baseUrl,
        Integer weight,
        Integer priority,
        Integer firstChunkTimeoutMs,
        Integer connectTimeoutMs,
        Integer readTimeoutMs,
        String healthCheckPath,
        Integer status,
        LocalDateTime createdAt,
        LocalDateTime updatedAt
) {
}
