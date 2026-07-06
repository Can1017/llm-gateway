package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.apikey.ApiKeyResponse;
import com.arkgateway.admin.dto.policy.CreateModelAccessPolicyRequest;
import com.arkgateway.admin.dto.policy.ModelAccessPolicyQuery;
import com.arkgateway.admin.dto.policy.ModelAccessPolicyResponse;
import com.arkgateway.admin.dto.policy.UpdateModelAccessPolicyRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.ApiKeyService;
import com.arkgateway.admin.service.ModelAccessPolicyService;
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
@RequestMapping("/api/model-access-policies")
@RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
public class ModelAccessPolicyController {

    private final AdminAuthService adminAuthService;
    private final ModelAccessPolicyService modelAccessPolicyService;
    private final ApiKeyService apiKeyService;

    public ModelAccessPolicyController(
            AdminAuthService adminAuthService,
            ModelAccessPolicyService modelAccessPolicyService,
            ApiKeyService apiKeyService) {
        this.adminAuthService = adminAuthService;
        this.modelAccessPolicyService = modelAccessPolicyService;
        this.apiKeyService = apiKeyService;
    }

    @PostMapping
    public ApiResponse<ModelAccessPolicyResponse> create(@Valid @RequestBody CreateModelAccessPolicyRequest request) {
        return ApiResponse.ok(modelAccessPolicyService.create(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}")
    public ApiResponse<ModelAccessPolicyResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(modelAccessPolicyService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<ModelAccessPolicyResponse>> list(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer isEnabled,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        ModelAccessPolicyQuery query = new ModelAccessPolicyQuery(tenantId, keyword, isEnabled, pageNo, pageSize);
        return ApiResponse.ok(modelAccessPolicyService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}")
    public ApiResponse<ModelAccessPolicyResponse> update(
            @PathVariable Long id,
            @Valid @RequestBody UpdateModelAccessPolicyRequest request) {
        return ApiResponse.ok(modelAccessPolicyService.update(id, request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}/keys")
    public ApiResponse<List<ApiKeyResponse>> listBoundKeys(@PathVariable Long id) {
        return ApiResponse.ok(apiKeyService.listByModelAccessPolicy(id, adminAuthService.requireCurrentAdmin()));
    }
}
