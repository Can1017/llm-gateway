package com.arkgateway.admin.dto.tenant;

import java.time.LocalDateTime;

public record TenantResponse(
        Long id,
        String code,
        String name,
        String contactEmail,
        String manager,
        Integer status,
        LocalDateTime createdAt,
        LocalDateTime updatedAt
) {
}
