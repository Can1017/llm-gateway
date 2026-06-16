package com.arkgateway.admin.controller;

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
    public ApiResponse<TenantResponse> create(@Valid @RequestBody CreateTenantRequest request) {
        return ApiResponse.ok(tenantService.create(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}")
    public ApiResponse<TenantResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(tenantService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<TenantResponse>> list(
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer status,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        TenantQuery query = new TenantQuery(keyword, status, pageNo, pageSize);
        return ApiResponse.ok(tenantService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}")
    public ApiResponse<TenantResponse> update(
            @PathVariable Long id,
            @Valid @RequestBody UpdateTenantRequest request) {
        return ApiResponse.ok(tenantService.update(id, request, adminAuthService.requireCurrentAdmin()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> delete(@PathVariable Long id) {
        tenantService.delete(id, adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(null);
    }
}
