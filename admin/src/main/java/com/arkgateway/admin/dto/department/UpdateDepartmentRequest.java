package com.arkgateway.admin.dto.department;

import com.arkgateway.admin.enums.EntityStatus;

public record UpdateDepartmentRequest(
        String name,
        Long parentId,
        EntityStatus status
) {
}
