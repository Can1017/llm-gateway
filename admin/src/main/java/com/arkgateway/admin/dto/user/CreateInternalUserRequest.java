package com.arkgateway.admin.dto.user;

import com.arkgateway.admin.enums.InternalUserType;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;

public record CreateInternalUserRequest(
        Long tenantId,
        @NotBlank String username,
        String displayName,
        String email,
        @NotNull InternalUserType userType,
        Long departmentId
) {
}
