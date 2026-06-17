package com.arkgateway.admin.dto.channelkey;

import jakarta.validation.constraints.NotBlank;

import java.time.LocalDateTime;

public record CreateChannelApiKeyRequest(
        @NotBlank String name,
        @NotBlank String upstreamKey,
        LocalDateTime expiresAt
) {
}
