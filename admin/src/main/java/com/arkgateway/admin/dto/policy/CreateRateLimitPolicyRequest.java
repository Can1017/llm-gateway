package com.arkgateway.admin.dto.policy;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;

public record CreateRateLimitPolicyRequest(
        @NotNull Long tenantId,
        @NotBlank String name,
        Integer rpmLimit,
        Integer tpmLimit,
        Integer dailyReqLimit,
        Integer dailyTokLimit,
        Integer concurrentLimit,
        Integer isEnabled
) {
}
