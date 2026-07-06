package com.arkgateway.admin.dto.policy;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotEmpty;
import jakarta.validation.constraints.NotNull;

import java.util.List;

public record CreateModelAccessPolicyRequest(
        @NotNull Long tenantId,
        @NotBlank String name,
        @NotEmpty List<String> allowedModels,
        List<String> deniedModels,
        Integer isEnabled
) {
}
