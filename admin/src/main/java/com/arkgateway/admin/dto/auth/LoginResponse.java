package com.arkgateway.admin.dto.auth;

public record LoginResponse(
        String token,
        Long adminUserId,
        String username,
        String role,
        Long tenantId
) {
}
