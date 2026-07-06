package com.arkgateway.admin.dto.apikey;

import com.arkgateway.admin.enums.BillingScope;
import com.arkgateway.admin.enums.ModelAccessTier;
import jakarta.validation.constraints.NotBlank;

public record CreateApiKeyRequest(
        @NotBlank String name,
        Long userId,
        Long departmentId,
        BillingScope billingScope,
        Long rateLimitPolicyId,
        Long modelAccessPolicyId,
        String allowedModels,
        ModelAccessTier modelAccessTier,
        Integer rpmLimit,
        Integer tpmLimit,
        Integer dailyReqLimit,
        Integer dailyTokenLimit,
        Integer concurrentLimit
) {
}
