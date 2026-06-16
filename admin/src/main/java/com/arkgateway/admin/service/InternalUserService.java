package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.user.CreateInternalUserRequest;
import com.arkgateway.admin.dto.user.InternalUserQuery;
import com.arkgateway.admin.dto.user.InternalUserResponse;
import com.arkgateway.admin.dto.user.UpdateInternalUserRequest;
import org.springframework.stereotype.Service;

@Service
public interface InternalUserService {

    InternalUserResponse create(CreateInternalUserRequest request, AdminUserContext operator);

    InternalUserResponse getById(Long id, AdminUserContext operator);

    PageResult<InternalUserResponse> list(InternalUserQuery query, AdminUserContext operator);

    InternalUserResponse update(Long id, UpdateInternalUserRequest request, AdminUserContext operator);

    void delete(Long id, AdminUserContext operator);
}
