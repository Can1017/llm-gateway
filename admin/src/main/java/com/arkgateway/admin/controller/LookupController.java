package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.dto.lookup.LookupOption;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.LookupService;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/api/lookups")
@RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
public class LookupController {

    private final AdminAuthService adminAuthService;
    private final LookupService lookupService;

    public LookupController(AdminAuthService adminAuthService, LookupService lookupService) {
        this.adminAuthService = adminAuthService;
        this.lookupService = lookupService;
    }

    @GetMapping("/tenants")
    public ApiResponse<List<LookupOption>> listTenants(
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer status,
            @RequestParam(required = false) Integer limit) {
        return ApiResponse.ok(lookupService.listTenants(
                adminAuthService.requireCurrentAdmin(),
                keyword,
                status,
                limit
        ));
    }

    @GetMapping("/channels")
    @RequireRole(AdminRole.SUPER_ADMIN)
    public ApiResponse<List<LookupOption>> listChannels(
            @RequestParam(required = false) Integer status,
            @RequestParam(required = false) Integer limit) {
        return ApiResponse.ok(lookupService.listChannels(
                adminAuthService.requireCurrentAdmin(),
                status,
                limit
        ));
    }

    @GetMapping("/users")
    public ApiResponse<List<LookupOption>> listUsers(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer status,
            @RequestParam(required = false) Integer limit) {
        return ApiResponse.ok(lookupService.listUsers(
                adminAuthService.requireCurrentAdmin(),
                tenantId,
                keyword,
                status,
                limit
        ));
    }

    @GetMapping("/departments")
    public ApiResponse<List<LookupOption>> listDepartments(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer status,
            @RequestParam(required = false) Integer limit) {
        return ApiResponse.ok(lookupService.listDepartments(
                adminAuthService.requireCurrentAdmin(),
                tenantId,
                keyword,
                status,
                limit
        ));
    }

    @GetMapping("/rate-limit-policies")
    public ApiResponse<List<LookupOption>> listRateLimitPolicies(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) Integer status,
            @RequestParam(required = false) Integer limit) {
        return ApiResponse.ok(lookupService.listRateLimitPolicies(
                adminAuthService.requireCurrentAdmin(),
                tenantId,
                status,
                limit
        ));
    }

    @GetMapping("/model-access-policies")
    public ApiResponse<List<LookupOption>> listModelAccessPolicies(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) Integer status,
            @RequestParam(required = false) Integer limit) {
        return ApiResponse.ok(lookupService.listModelAccessPolicies(
                adminAuthService.requireCurrentAdmin(),
                tenantId,
                status,
                limit
        ));
    }

    @GetMapping("/api-keys")
    public ApiResponse<List<LookupOption>> listApiKeys(
            @RequestParam Long tenantId,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer status,
            @RequestParam(required = false) Integer limit) {
        return ApiResponse.ok(lookupService.listApiKeys(
                adminAuthService.requireCurrentAdmin(),
                tenantId,
                keyword,
                status != null ? status : EntityStatus.ENABLED.getCode(),
                limit
        ));
    }
}
