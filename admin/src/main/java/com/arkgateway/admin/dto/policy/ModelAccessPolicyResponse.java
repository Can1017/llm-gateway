package com.arkgateway.admin.dto.policy;

import java.time.LocalDateTime;
import java.util.List;

public record ModelAccessPolicyResponse(
        Long id,
        Long tenantId,
        String name,
        List<String> allowedModels,
        List<String> deniedModels,
        Integer isEnabled,
        LocalDateTime createdAt,
        LocalDateTime updatedAt
) {
}
