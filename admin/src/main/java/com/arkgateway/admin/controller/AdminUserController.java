package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.admin.AdminUserQuery;
import com.arkgateway.admin.dto.admin.AdminUserResponse;
import com.arkgateway.admin.dto.admin.CreateAdminUserRequest;
import com.arkgateway.admin.dto.admin.UpdateAdminUserRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.AdminUserService;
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
@RequestMapping("/api/admin/users")
@RequireRole(AdminRole.SUPER_ADMIN)
public class AdminUserController {

    private final AdminAuthService adminAuthService;
    private final AdminUserService adminUserService;

    public AdminUserController(AdminAuthService adminAuthService, AdminUserService adminUserService) {
        this.adminAuthService = adminAuthService;
        this.adminUserService = adminUserService;
    }

    @PostMapping
    public ApiResponse<AdminUserResponse> create(@Valid @RequestBody CreateAdminUserRequest request) {
        return ApiResponse.ok(adminUserService.createAdmin(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}")
    public ApiResponse<AdminUserResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(adminUserService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<AdminUserResponse>> list(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) String role,
            @RequestParam(required = false) Integer status,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        AdminUserQuery query = new AdminUserQuery(tenantId, role, status, pageNo, pageSize);
        return ApiResponse.ok(adminUserService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}")
    public ApiResponse<AdminUserResponse> update(
            @PathVariable Long id,
            @Valid @RequestBody UpdateAdminUserRequest request) {
        return ApiResponse.ok(adminUserService.update(id, request, adminAuthService.requireCurrentAdmin()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> disable(@PathVariable Long id) {
        adminUserService.disable(id, adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(null);
    }
}
