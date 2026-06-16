package com.arkgateway.admin.common;

public record AdminUserContext(
        Long adminUserId,
        String username,
        String role,
        Long tenantId
) {
}
