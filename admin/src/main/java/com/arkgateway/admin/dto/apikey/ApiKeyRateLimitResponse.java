package com.arkgateway.admin.dto.apikey;

import java.time.LocalDateTime;

public record ApiKeyRateLimitResponse(
        Long apiKeyId,
        Integer rpmLimit,
        Integer tpmLimit,
        Integer dailyReqLimit,
        Integer dailyTokenLimit,
        Integer concurrentLimit,
        Integer status,
        LocalDateTime updatedAt
) {
}
