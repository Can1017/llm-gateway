package com.arkgateway.admin.dto.department;

public record DepartmentQuery(
        Long tenantId,
        Long parentId,
        String keyword,
        Integer status,
        long pageNo,
        long pageSize
) {
    public DepartmentQuery {
        if (pageNo <= 0) {
            pageNo = 1;
        }
        if (pageSize <= 0) {
            pageSize = 20;
        }
    }
}
