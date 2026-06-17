package com.arkgateway.admin.controller;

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
    public ApiResponse<InternalUserResponse> create(@Valid @RequestBody CreateInternalUserRequest request) {
        return ApiResponse.ok(internalUserService.create(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}")
    public ApiResponse<InternalUserResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(internalUserService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<InternalUserResponse>> list(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) Long departmentId,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer status,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        InternalUserQuery query = new InternalUserQuery(tenantId, departmentId, keyword, status, pageNo, pageSize);
        return ApiResponse.ok(internalUserService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}")
    public ApiResponse<InternalUserResponse> update(
            @PathVariable Long id,
            @Valid @RequestBody UpdateInternalUserRequest request) {
        return ApiResponse.ok(internalUserService.update(id, request, adminAuthService.requireCurrentAdmin()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> delete(@PathVariable Long id) {
        internalUserService.delete(id, adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(null);
    }
}
