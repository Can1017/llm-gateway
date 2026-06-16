package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.tenant.CreateTenantRequest;
import com.arkgateway.admin.dto.tenant.TenantQuery;
import com.arkgateway.admin.dto.tenant.TenantResponse;
import com.arkgateway.admin.dto.tenant.UpdateTenantRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.TenantService;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/tenants")
@RequireRole(AdminRole.SUPER_ADMIN)
public class TenantController {

    private final AdminAuthService adminAuthService;
    private final TenantService tenantService;

    public TenantController(AdminAuthService adminAuthService, TenantService tenantService) {
        this.adminAuthService = adminAuthService;
        this.tenantService = tenantService;
    }

    @PostMapping
    public ApiResponse<TenantResponse> create(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @Valid @RequestBody CreateTenantRequest request) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(tenantService.create(request, operator));
    }

    @GetMapping("/{id}")
    public ApiResponse<TenantResponse> getById(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(tenantService.getById(id, operator));
    }

    @GetMapping
    public ApiResponse<PageResult<TenantResponse>> list(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer status,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        TenantQuery query = new TenantQuery(keyword, status, pageNo, pageSize);
        return ApiResponse.ok(tenantService.list(query, operator));
    }

    @PutMapping("/{id}")
    public ApiResponse<TenantResponse> update(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id,
            @Valid @RequestBody UpdateTenantRequest request) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(tenantService.update(id, request, operator));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> delete(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        tenantService.delete(id, operator);
        return ApiResponse.ok(null);
    }
}
