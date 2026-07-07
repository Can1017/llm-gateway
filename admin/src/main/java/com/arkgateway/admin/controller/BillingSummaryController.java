package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.dto.billing.BillingSummaryResponse;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.BillingSummaryService;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.time.LocalDate;

@RestController
@RequestMapping("/api/billing")
@RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
public class BillingSummaryController {

    private final AdminAuthService adminAuthService;
    private final BillingSummaryService billingSummaryService;

    public BillingSummaryController(
            AdminAuthService adminAuthService,
            BillingSummaryService billingSummaryService) {
        this.adminAuthService = adminAuthService;
        this.billingSummaryService = billingSummaryService;
    }

    @GetMapping("/summary")
    public ApiResponse<BillingSummaryResponse> summary(
            @RequestParam(name = "tenant_id", required = false) Long tenantId,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate start,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate end) {
        return ApiResponse.ok(billingSummaryService.getSummary(
                tenantId,
                start,
                end,
                adminAuthService.requireCurrentAdmin()));
    }
}
