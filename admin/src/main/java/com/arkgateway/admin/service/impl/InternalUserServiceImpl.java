package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.user.CreateInternalUserRequest;
import com.arkgateway.admin.dto.user.InternalUserQuery;
import com.arkgateway.admin.dto.user.InternalUserResponse;
import com.arkgateway.admin.dto.user.UpdateInternalUserRequest;
import com.arkgateway.admin.service.InternalUserService;
import org.springframework.stereotype.Service;

@Service
public class InternalUserServiceImpl implements InternalUserService {
    @Override
    public InternalUserResponse create(CreateInternalUserRequest request, AdminUserContext operator) {
        return null;
    }

    @Override
    public InternalUserResponse getById(Long id, AdminUserContext operator) {
        return null;
    }

    @Override
    public PageResult<InternalUserResponse> list(InternalUserQuery query, AdminUserContext operator) {
        return null;
    }

    @Override
    public InternalUserResponse update(Long id, UpdateInternalUserRequest request, AdminUserContext operator) {
        return null;
    }

    @Override
    public void delete(Long id, AdminUserContext operator) {

    }
}
