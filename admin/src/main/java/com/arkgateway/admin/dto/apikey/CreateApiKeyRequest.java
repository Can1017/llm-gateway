package com.arkgateway.admin.dto.apikey;

import com.arkgateway.admin.enums.BillingScope;
import jakarta.validation.constraints.NotBlank;

public record CreateApiKeyRequest(
        @NotBlank String name,
        Long userId,
        Long departmentId,
        BillingScope billingScope
) {
}
