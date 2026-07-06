package com.arkgateway.admin.dto.policy;

public record RateLimitPolicyQuery(
        Long tenantId,
        String keyword,
        Integer isEnabled,
        long pageNo,
        long pageSize
) {
}
