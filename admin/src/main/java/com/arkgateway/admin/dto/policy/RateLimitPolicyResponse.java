package com.arkgateway.admin.dto.policy;

import java.time.LocalDateTime;

public record RateLimitPolicyResponse(
        Long id,
        Long tenantId,
        String name,
        Integer rpmLimit,
        Integer tpmLimit,
        Integer dailyReqLimit,
        Integer dailyTokLimit,
        Integer concurrentLimit,
        Integer isEnabled,
        LocalDateTime createdAt,
        LocalDateTime updatedAt
) {
}
