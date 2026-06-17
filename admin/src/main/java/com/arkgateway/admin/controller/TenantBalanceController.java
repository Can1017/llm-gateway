package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.dto.balance.BalanceResponse;
import com.arkgateway.admin.dto.balance.BalanceTopUpRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.BalanceService;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/tenants/{tenantId}/balance")
public class TenantBalanceController {

    private final AdminAuthService adminAuthService;
    private final BalanceService balanceService;

    public TenantBalanceController(AdminAuthService adminAuthService, BalanceService balanceService) {
        this.adminAuthService = adminAuthService;
        this.balanceService = balanceService;
    }

    @GetMapping
    @RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
    public ApiResponse<BalanceResponse> getBalance(@PathVariable Long tenantId) {
        return ApiResponse.ok(balanceService.getTenantBalance(tenantId, adminAuthService.requireCurrentAdmin()));
    }

    @PostMapping
    @RequireRole(AdminRole.SUPER_ADMIN)
    public ApiResponse<BalanceResponse> topUp(
            @PathVariable Long tenantId,
            @Valid @RequestBody BalanceTopUpRequest request) {
        return ApiResponse.ok(balanceService.topUpTenantBalance(tenantId, request, adminAuthService.requireCurrentAdmin()));
    }
}
