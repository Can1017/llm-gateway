package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.apikey.ApiKeyQuery;
import com.arkgateway.admin.dto.apikey.ApiKeyRateLimitResponse;
import com.arkgateway.admin.dto.apikey.ApiKeyResponse;
import com.arkgateway.admin.dto.apikey.CreateApiKeyRequest;
import com.arkgateway.admin.dto.apikey.CreateApiKeyResult;
import com.arkgateway.admin.dto.apikey.UpdateApiKeyRateLimitRequest;
import com.arkgateway.admin.dto.apikey.UpdateApiKeyRequest;

import java.util.List;

public interface ApiKeyService {

    CreateApiKeyResult createForTenant(Long tenantId, CreateApiKeyRequest request, AdminUserContext operator);

    ApiKeyResponse getById(Long id, AdminUserContext operator);

    PageResult<ApiKeyResponse> list(ApiKeyQuery query, AdminUserContext operator);

    ApiKeyResponse update(Long id, UpdateApiKeyRequest request, AdminUserContext operator);

    List<ApiKeyResponse> listByRateLimitPolicy(Long policyId, AdminUserContext operator);

    List<ApiKeyResponse> listByModelAccessPolicy(Long policyId, AdminUserContext operator);

    void disable(Long id, AdminUserContext operator);

    ApiKeyRateLimitResponse getRateLimit(Long id, AdminUserContext operator);

    ApiKeyRateLimitResponse updateRateLimit(Long id, UpdateApiKeyRateLimitRequest request, AdminUserContext operator);
}
