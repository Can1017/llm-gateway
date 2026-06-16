package com.arkgateway.admin.dto.tenant;

import jakarta.validation.constraints.NotBlank;

public record CreateTenantRequest(
        @NotBlank String code,
        @NotBlank String name,
        String contactEmail,
        String manager
) {
}
