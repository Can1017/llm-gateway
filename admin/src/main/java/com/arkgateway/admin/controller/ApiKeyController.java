package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.dto.apikey.ApiKeyRateLimitResponse;
import com.arkgateway.admin.dto.apikey.ApiKeyResponse;
import com.arkgateway.admin.dto.apikey.CreateApiKeyRequest;
import com.arkgateway.admin.dto.apikey.CreateApiKeyResult;
import com.arkgateway.admin.dto.apikey.UpdateApiKeyRateLimitRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.ApiKeyService;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api")
@RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
public class ApiKeyController {

    private final AdminAuthService adminAuthService;
    private final ApiKeyService apiKeyService;

    public ApiKeyController(AdminAuthService adminAuthService, ApiKeyService apiKeyService) {
        this.adminAuthService = adminAuthService;
        this.apiKeyService = apiKeyService;
    }

    @PostMapping("/tenants/{tenantId}/keys")
    public ApiResponse<CreateApiKeyResult> createForTenant(
            @PathVariable Long tenantId,
            @Valid @RequestBody CreateApiKeyRequest request) {
        return ApiResponse.ok(apiKeyService.createForTenant(tenantId, request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/keys/{id}")
    public ApiResponse<ApiKeyResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(apiKeyService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/keys/{id}/disable")
    public ApiResponse<Void> disable(@PathVariable Long id) {
        apiKeyService.disable(id, adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(null);
    }

    @GetMapping("/keys/{id}/ratelimit")
    public ApiResponse<ApiKeyRateLimitResponse> getRateLimit(@PathVariable Long id) {
        return ApiResponse.ok(apiKeyService.getRateLimit(id, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/keys/{id}/ratelimit")
    public ApiResponse<ApiKeyRateLimitResponse> updateRateLimit(
            @PathVariable Long id,
            @Valid @RequestBody UpdateApiKeyRateLimitRequest request) {
        return ApiResponse.ok(apiKeyService.updateRateLimit(id, request, adminAuthService.requireCurrentAdmin()));
    }
}
