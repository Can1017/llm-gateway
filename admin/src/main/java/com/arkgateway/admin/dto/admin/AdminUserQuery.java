package com.arkgateway.admin.dto.admin;

public record AdminUserQuery(
        Long tenantId,
        String role,
        Integer status,
        long pageNo,
        long pageSize
) {
    public AdminUserQuery {
        if (pageNo <= 0) {
            pageNo = 1;
        }
        if (pageSize <= 0) {
            pageSize = 20;
        }
    }
}
