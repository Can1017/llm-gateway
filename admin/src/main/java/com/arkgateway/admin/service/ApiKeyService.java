package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.apikey.ApiKeyResponse;
import com.arkgateway.admin.dto.apikey.CreateApiKeyRequest;
import com.arkgateway.admin.dto.apikey.CreateApiKeyResult;
import org.springframework.stereotype.Service;

@Service
public interface ApiKeyService {

    CreateApiKeyResult createForTenant(Long tenantId, CreateApiKeyRequest request, AdminUserContext operator);

    ApiKeyResponse getById(Long id, AdminUserContext operator);

    void disable(Long id, AdminUserContext operator);
}
