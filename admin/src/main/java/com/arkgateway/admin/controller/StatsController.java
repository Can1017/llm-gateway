package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.dto.stats.CacheHitRateItemResponse;
import com.arkgateway.admin.dto.stats.UsageStatsItemResponse;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.CacheHitRateGroupBy;
import com.arkgateway.admin.enums.UsageGroupBy;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.StatsService;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.time.LocalDate;
import java.util.List;

@RestController
@RequestMapping("/api/stats")
@RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
public class StatsController {

    private final AdminAuthService adminAuthService;
    private final StatsService statsService;

    public StatsController(AdminAuthService adminAuthService, StatsService statsService) {
        this.adminAuthService = adminAuthService;
        this.statsService = statsService;
    }

    /**
     * Token usage and cost breakdown from {@code billing_ledger} aggregates.
     *
     * @param group_by api_key | user | department | model | channel | date | hour (default: date)
     */
    @GetMapping("/tenants/{tenantId}/usage")
    public ApiResponse<List<UsageStatsItemResponse>> tenantUsage(
            @PathVariable Long tenantId,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate start,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate end,
            @RequestParam(name = "group_by", defaultValue = "date") String groupBy) {
        UsageGroupBy resolvedGroupBy = UsageGroupBy.fromParam(groupBy);
        List<UsageStatsItemResponse> items = statsService.getTenantUsage(
                tenantId,
                start,
                end,
                resolvedGroupBy,
                adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(items);
    }

    /**
     * Prompt cache hit rate from {@code billing_ledger} cache token columns.
     *
     * @param group_by model | user | department (default: model)
     */
    @GetMapping("/tenants/{tenantId}/cache-hit-rate")
    public ApiResponse<List<CacheHitRateItemResponse>> tenantCacheHitRate(
            @PathVariable Long tenantId,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate start,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate end,
            @RequestParam(name = "group_by", defaultValue = "model") String groupBy) {
        CacheHitRateGroupBy resolvedGroupBy = CacheHitRateGroupBy.fromParam(groupBy);
        List<CacheHitRateItemResponse> items = statsService.getTenantCacheHitRate(
                tenantId,
                start,
                end,
                resolvedGroupBy,
                adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(items);
    }
}
