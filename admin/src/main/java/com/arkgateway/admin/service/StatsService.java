package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.stats.CacheHitRateItemResponse;
import com.arkgateway.admin.dto.stats.UsageStatsItemResponse;
import com.arkgateway.admin.enums.CacheHitRateGroupBy;
import com.arkgateway.admin.enums.UsageGroupBy;

import java.time.LocalDate;
import java.util.List;

public interface StatsService {

    List<UsageStatsItemResponse> getTenantUsage(
            Long tenantId,
            LocalDate start,
            LocalDate end,
            UsageGroupBy groupBy,
            AdminUserContext operator);

    List<CacheHitRateItemResponse> getTenantCacheHitRate(
            Long tenantId,
            LocalDate start,
            LocalDate end,
            CacheHitRateGroupBy groupBy,
            AdminUserContext operator);
}
