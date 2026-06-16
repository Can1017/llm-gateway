package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.tenant.CreateTenantRequest;
import com.arkgateway.admin.dto.tenant.TenantQuery;
import com.arkgateway.admin.dto.tenant.TenantResponse;
import com.arkgateway.admin.dto.tenant.UpdateTenantRequest;
import com.arkgateway.admin.service.TenantService;
import org.springframework.stereotype.Service;

@Service
public class TenantServiceImpl implements TenantService {
    @Override
    public TenantResponse create(CreateTenantRequest request, AdminUserContext operator) {
        return null;
    }

    @Override
    public TenantResponse getById(Long id, AdminUserContext operator) {
        return null;
    }

    @Override
    public PageResult<TenantResponse> list(TenantQuery query, AdminUserContext operator) {
        return null;
    }

    @Override
    public TenantResponse update(Long id, UpdateTenantRequest request, AdminUserContext operator) {
        return null;
    }

    @Override
    public void delete(Long id, AdminUserContext operator) {

    }
}
