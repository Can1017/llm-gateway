package com.arkgateway.admin.dto.user;

import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.enums.InternalUserType;

public record UpdateInternalUserRequest(
        String displayName,
        String email,
        InternalUserType userType,
        Long departmentId,
        EntityStatus status
) {
}
