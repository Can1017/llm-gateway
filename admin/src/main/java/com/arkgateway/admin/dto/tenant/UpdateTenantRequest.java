package com.arkgateway.admin.dto.tenant;

import com.arkgateway.admin.enums.EntityStatus;

public record UpdateTenantRequest(
        String name,
        String contactEmail,
        String manager,
        EntityStatus status
) {
}
