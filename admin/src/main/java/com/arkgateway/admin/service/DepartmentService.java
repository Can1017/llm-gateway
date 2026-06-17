package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.department.CreateDepartmentRequest;
import com.arkgateway.admin.dto.department.DepartmentQuery;
import com.arkgateway.admin.dto.department.DepartmentResponse;
import com.arkgateway.admin.dto.department.UpdateDepartmentRequest;

public interface DepartmentService {

    DepartmentResponse create(CreateDepartmentRequest request, AdminUserContext operator);

    DepartmentResponse getById(Long id, AdminUserContext operator);

    PageResult<DepartmentResponse> list(DepartmentQuery query, AdminUserContext operator);

    DepartmentResponse update(Long id, UpdateDepartmentRequest request, AdminUserContext operator);

    void delete(Long id, AdminUserContext operator);
}
