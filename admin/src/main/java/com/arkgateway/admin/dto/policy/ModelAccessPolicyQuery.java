package com.arkgateway.admin.dto.policy;

public record ModelAccessPolicyQuery(
        Long tenantId,
        String keyword,
        Integer isEnabled,
        long pageNo,
        long pageSize
) {
}
