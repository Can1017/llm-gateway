package com.arkgateway.admin.dto.admin;

import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;

public record UpdateAdminUserRequest(
        String password,
        AdminRole role,
        Long tenantId,
        EntityStatus status
) {
}
