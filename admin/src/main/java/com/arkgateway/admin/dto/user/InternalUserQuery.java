package com.arkgateway.admin.dto.user;

public record InternalUserQuery(
        Long tenantId,
        Long departmentId,
        String keyword,
        Integer status,
        long pageNo,
        long pageSize
) {
    public InternalUserQuery {
        if (pageNo <= 0) {
            pageNo = 1;
        }
        if (pageSize <= 0) {
            pageSize = 20;
        }
    }
}
