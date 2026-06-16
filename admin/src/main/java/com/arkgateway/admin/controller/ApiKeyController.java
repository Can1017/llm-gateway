package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.dto.apikey.ApiKeyResponse;
import com.arkgateway.admin.dto.apikey.CreateApiKeyRequest;
import com.arkgateway.admin.dto.apikey.CreateApiKeyResult;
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
import org.springframework.web.bind.annotation.RequestHeader;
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
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long tenantId,
            @Valid @RequestBody CreateApiKeyRequest request) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(apiKeyService.createForTenant(tenantId, request, operator));
    }

    @GetMapping("/keys/{id}")
    public ApiResponse<ApiKeyResponse> getById(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(apiKeyService.getById(id, operator));
    }

    @PutMapping("/keys/{id}/disable")
    public ApiResponse<Void> disable(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        apiKeyService.disable(id, operator);
        return ApiResponse.ok(null);
    }
}
