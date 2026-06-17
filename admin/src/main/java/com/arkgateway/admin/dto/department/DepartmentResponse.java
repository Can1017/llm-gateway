package com.arkgateway.admin.dto.department;

import java.time.LocalDateTime;

public record DepartmentResponse(
        Long id,
        Long tenantId,
        Long parentId,
        String code,
        String name,
        Integer status,
        LocalDateTime createdAt,
        LocalDateTime updatedAt
) {
}
