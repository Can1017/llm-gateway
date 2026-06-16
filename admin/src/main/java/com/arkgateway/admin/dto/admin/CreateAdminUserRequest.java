package com.arkgateway.admin.dto.admin;

import com.arkgateway.admin.enums.AdminRole;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;

public record CreateAdminUserRequest(
        @NotBlank String username,
        @NotBlank String password,
        @NotNull AdminRole role,
        Long tenantId
) {
}
