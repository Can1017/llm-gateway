package com.arkgateway.admin.dto.tenant;

public record TenantQuery(
        String keyword,
        Integer status,
        long pageNo,
        long pageSize
) {
    public TenantQuery {
        if (pageNo <= 0) {
            pageNo = 1;
        }
        if (pageSize <= 0) {
            pageSize = 20;
        }
    }
}
