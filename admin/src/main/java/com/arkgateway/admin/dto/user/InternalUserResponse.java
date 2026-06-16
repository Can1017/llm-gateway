package com.arkgateway.admin.dto.user;

import java.time.LocalDateTime;

public record InternalUserResponse(
        Long id,
        Long tenantId,
        Long departmentId,
        String username,
        String displayName,
        String email,
        String userType,
        Integer status,
        LocalDateTime createdAt,
        LocalDateTime updatedAt
) {
}
