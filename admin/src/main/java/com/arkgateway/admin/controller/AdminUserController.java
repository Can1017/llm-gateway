package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.AdminUserContext;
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
import org.springframework.web.bind.annotation.RequestHeader;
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
    public ApiResponse<AdminUserResponse> create(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @Valid @RequestBody CreateAdminUserRequest request) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(adminUserService.createAdmin(request, operator));
    }

    @GetMapping("/{id}")
    public ApiResponse<AdminUserResponse> getById(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(adminUserService.getById(id, operator));
    }

    @GetMapping
    public ApiResponse<PageResult<AdminUserResponse>> list(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) String role,
            @RequestParam(required = false) Integer status,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        AdminUserQuery query = new AdminUserQuery(tenantId, role, status, pageNo, pageSize);
        return ApiResponse.ok(adminUserService.list(query, operator));
    }

    @PutMapping("/{id}")
    public ApiResponse<AdminUserResponse> update(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id,
            @Valid @RequestBody UpdateAdminUserRequest request) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(adminUserService.update(id, request, operator));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> disable(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        adminUserService.disable(id, operator);
        return ApiResponse.ok(null);
    }
}
