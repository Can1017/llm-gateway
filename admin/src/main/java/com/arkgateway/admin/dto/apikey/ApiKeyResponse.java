package com.arkgateway.admin.dto.apikey;

import java.time.LocalDateTime;

public record ApiKeyResponse(
        Long id,
        Long tenantId,
        Long departmentId,
        Long userId,
        String billingScope,
        String name,
        String keyPrefix,
        String allowedModels,
        String modelAccessTier,
        Long rateLimitPolicyId,
        Long modelAccessPolicyId,
        Integer status,
        LocalDateTime expiresAt,
        LocalDateTime createdAt
) {
}
