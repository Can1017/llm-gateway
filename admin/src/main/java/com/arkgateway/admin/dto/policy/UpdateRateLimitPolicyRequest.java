package com.arkgateway.admin.dto.policy;

public record UpdateRateLimitPolicyRequest(
        String name,
        Integer rpmLimit,
        Integer tpmLimit,
        Integer dailyReqLimit,
        Integer dailyTokLimit,
        Integer concurrentLimit,
        Integer isEnabled
) {
}
