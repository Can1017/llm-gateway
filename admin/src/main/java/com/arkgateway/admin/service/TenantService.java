package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.tenant.CreateTenantRequest;
import com.arkgateway.admin.dto.tenant.TenantQuery;
import com.arkgateway.admin.dto.tenant.TenantResponse;
import com.arkgateway.admin.dto.tenant.UpdateTenantRequest;
import org.springframework.stereotype.Service;

@Service
public interface TenantService {

    TenantResponse create(CreateTenantRequest request, AdminUserContext operator);

    TenantResponse getById(Long id, AdminUserContext operator);

    PageResult<TenantResponse> list(TenantQuery query, AdminUserContext operator);

    TenantResponse update(Long id, UpdateTenantRequest request, AdminUserContext operator);

    void delete(Long id, AdminUserContext operator);
}
