package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.apikey.ApiKeyResponse;
import com.arkgateway.admin.dto.apikey.CreateApiKeyRequest;
import com.arkgateway.admin.dto.apikey.CreateApiKeyResult;
import com.arkgateway.admin.service.ApiKeyService;
import org.springframework.stereotype.Service;

@Service
public class ApiKeyServiceImpl implements ApiKeyService {
    @Override
    public CreateApiKeyResult createForTenant(Long tenantId, CreateApiKeyRequest request, AdminUserContext operator) {
        return null;
    }

    @Override
    public ApiKeyResponse getById(Long id, AdminUserContext operator) {
        return null;
    }

    @Override
    public void disable(Long id, AdminUserContext operator) {

    }
}
