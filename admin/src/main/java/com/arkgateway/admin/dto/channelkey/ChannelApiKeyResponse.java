package com.arkgateway.admin.dto.channelkey;

import java.time.LocalDateTime;

public record ChannelApiKeyResponse(
        Long id,
        Long channelId,
        String name,
        String keyPrefix,
        Integer status,
        LocalDateTime expiresAt,
        LocalDateTime lastUsedAt,
        LocalDateTime createdAt,
        LocalDateTime updatedAt
) {
}
