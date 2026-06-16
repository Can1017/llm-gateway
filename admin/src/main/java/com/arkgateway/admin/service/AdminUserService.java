package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.admin.AdminUserQuery;
import com.arkgateway.admin.dto.admin.AdminUserResponse;
import com.arkgateway.admin.dto.admin.CreateAdminUserRequest;
import com.arkgateway.admin.dto.admin.UpdateAdminUserRequest;
import org.springframework.stereotype.Service;

@Service
public interface AdminUserService {

    AdminUserResponse createAdmin(CreateAdminUserRequest request, AdminUserContext operator);

    AdminUserResponse getById(Long id, AdminUserContext operator);

    PageResult<AdminUserResponse> list(AdminUserQuery query, AdminUserContext operator);

    AdminUserResponse update(Long id, UpdateAdminUserRequest request, AdminUserContext operator);

    void disable(Long id, AdminUserContext operator);
}
