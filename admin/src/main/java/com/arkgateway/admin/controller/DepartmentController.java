package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.department.CreateDepartmentRequest;
import com.arkgateway.admin.dto.department.DepartmentQuery;
import com.arkgateway.admin.dto.department.DepartmentResponse;
import com.arkgateway.admin.dto.department.UpdateDepartmentRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.DepartmentService;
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
@RequestMapping("/api/departments")
@RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
public class DepartmentController {

    private final AdminAuthService adminAuthService;
    private final DepartmentService departmentService;

    public DepartmentController(AdminAuthService adminAuthService, DepartmentService departmentService) {
        this.adminAuthService = adminAuthService;
        this.departmentService = departmentService;
    }

    @PostMapping
    public ApiResponse<DepartmentResponse> create(@Valid @RequestBody CreateDepartmentRequest request) {
        return ApiResponse.ok(departmentService.create(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}")
    public ApiResponse<DepartmentResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(departmentService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<DepartmentResponse>> list(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) Long parentId,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) Integer status,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        DepartmentQuery query = new DepartmentQuery(tenantId, parentId, keyword, status, pageNo, pageSize);
        return ApiResponse.ok(departmentService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}")
    public ApiResponse<DepartmentResponse> update(
            @PathVariable Long id,
            @Valid @RequestBody UpdateDepartmentRequest request) {
        return ApiResponse.ok(departmentService.update(id, request, adminAuthService.requireCurrentAdmin()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> delete(@PathVariable Long id) {
        departmentService.delete(id, adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(null);
    }
}
