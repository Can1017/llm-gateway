package com.arkgateway.admin.dto.department;

import jakarta.validation.constraints.NotBlank;

public record CreateDepartmentRequest(
        Long tenantId,
        Long parentId,
        @NotBlank String code,
        @NotBlank String name
) {
}
