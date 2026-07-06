package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.apikey.ApiKeyResponse;
import com.arkgateway.admin.dto.policy.CreateRateLimitPolicyRequest;
import com.arkgateway.admin.dto.policy.RateLimitPolicyQuery;
import com.arkgateway.admin.dto.policy.RateLimitPolicyResponse;
import com.arkgateway.admin.dto.policy.UpdateRateLimitPolicyRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.ApiKeyService;
import com.arkgateway.admin.service.RateLimitPolicyService;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/api/rate-limit-policies")
@RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
public class RateLimitPolicyController {

    private final AdminAuthService adminAuthService;
    private final RateLimitPolicyService rateLimitPolicyService;
    private final ApiKeyService apiKeyService;

    public RateLimitPolicyController(
            AdminAuthService adminAuthService,
            RateLimitPolicyService rateLimitPolicyService,
            ApiKeyService apiKeyService) {
        this.adminAuthService = adminAuthService;
        this.rateLimitPolicyService = rateLimitPolicyService;
        this.apiKeyService = apiKeyService;
    }

    @PostMapping
    public ApiResponse<RateLimitPolicyResponse> create(@Valid @RequestBody CreateRateLimitPolicyRequest request) {
        return ApiResponse.ok(rateLimitPolicyService.create(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}")
    public ApiResponse<RateLimitPolicyResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(rateLimitPolicyService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<RateLimitPolicyResponse>> list(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer isEnabled,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        RateLimitPolicyQuery query = new RateLimitPolicyQuery(tenantId, keyword, isEnabled, pageNo, pageSize);
        return ApiResponse.ok(rateLimitPolicyService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}")
    public ApiResponse<RateLimitPolicyResponse> update(
            @PathVariable Long id,
            @Valid @RequestBody UpdateRateLimitPolicyRequest request) {
        return ApiResponse.ok(rateLimitPolicyService.update(id, request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}/keys")
    public ApiResponse<List<ApiKeyResponse>> listBoundKeys(@PathVariable Long id) {
        return ApiResponse.ok(apiKeyService.listByRateLimitPolicy(id, adminAuthService.requireCurrentAdmin()));
    }
}
