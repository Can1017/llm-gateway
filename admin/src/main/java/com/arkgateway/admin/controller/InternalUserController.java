package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.user.CreateInternalUserRequest;
import com.arkgateway.admin.dto.user.InternalUserQuery;
import com.arkgateway.admin.dto.user.InternalUserResponse;
import com.arkgateway.admin.dto.user.UpdateInternalUserRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.InternalUserService;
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
@RequestMapping("/api/users")
@RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
public class InternalUserController {

    private final AdminAuthService adminAuthService;
    private final InternalUserService internalUserService;

    public InternalUserController(AdminAuthService adminAuthService, InternalUserService internalUserService) {
        this.adminAuthService = adminAuthService;
        this.internalUserService = internalUserService;
    }

    @PostMapping
    public ApiResponse<InternalUserResponse> create(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @Valid @RequestBody CreateInternalUserRequest request) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(internalUserService.create(request, operator));
    }

    @GetMapping("/{id}")
    public ApiResponse<InternalUserResponse> getById(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(internalUserService.getById(id, operator));
    }

    @GetMapping
    public ApiResponse<PageResult<InternalUserResponse>> list(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @RequestParam(required = false) Long departmentId,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer status,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        InternalUserQuery query = new InternalUserQuery(departmentId, keyword, status, pageNo, pageSize);
        return ApiResponse.ok(internalUserService.list(query, operator));
    }

    @PutMapping("/{id}")
    public ApiResponse<InternalUserResponse> update(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id,
            @Valid @RequestBody UpdateInternalUserRequest request) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        return ApiResponse.ok(internalUserService.update(id, request, operator));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> delete(
            @RequestHeader("X-Admin-User-Id") Long adminUserId,
            @PathVariable Long id) {
        AdminUserContext operator = adminAuthService.getCurrentAdmin(adminUserId);
        internalUserService.delete(id, operator);
        return ApiResponse.ok(null);
    }
}
