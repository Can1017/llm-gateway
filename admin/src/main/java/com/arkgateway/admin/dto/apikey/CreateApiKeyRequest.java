package com.arkgateway.admin.dto.apikey;

import jakarta.validation.constraints.NotBlank;

public record CreateApiKeyRequest(
        @NotBlank String name,
        Long userId,
        Long departmentId
) {
}
