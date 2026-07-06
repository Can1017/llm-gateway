package com.arkgateway.admin.gateway;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record ApiKeyContext(
        Long apiKeyId,
        Long tenantId,
        Long departmentId,
        Long userId,
        String billingScope,
        Integer status,
        String keyPrefix,
        ApiKeyRateLimitPolicy rateLimitPolicy,
        String allowedModels,
        String modelAccessTier
) {
}
