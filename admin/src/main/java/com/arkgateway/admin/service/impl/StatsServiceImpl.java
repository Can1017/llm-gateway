package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.stats.CacheHitRateItemResponse;
import com.arkgateway.admin.dto.stats.StatsCacheHitAggregateRow;
import com.arkgateway.admin.dto.stats.StatsUsageAggregateRow;
import com.arkgateway.admin.dto.stats.UsageStatsItemResponse;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.CacheHitRateGroupBy;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.enums.UsageGroupBy;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.BillingLedgerStatsMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.StatsService;
import com.arkgateway.admin.util.CacheHitRateCalculator;
import com.arkgateway.admin.util.CostUnitsConverter;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.ZoneOffset;
import java.util.Comparator;
import java.util.List;
import java.util.Objects;

@Service
public class StatsServiceImpl implements StatsService {

    private static final int DEFAULT_LOOKBACK_DAYS = 7;

    private final BillingLedgerStatsMapper billingLedgerStatsMapper;
    private final TenantMapper tenantMapper;

    public StatsServiceImpl(BillingLedgerStatsMapper billingLedgerStatsMapper, TenantMapper tenantMapper) {
        this.billingLedgerStatsMapper = billingLedgerStatsMapper;
        this.tenantMapper = tenantMapper;
    }

    @Override
    public List<UsageStatsItemResponse> getTenantUsage(
            Long tenantId,
            LocalDate start,
            LocalDate end,
            UsageGroupBy groupBy,
            AdminUserContext operator) {
        assertCanReadTenantStats(operator, tenantId);
        requireEnabledTenant(tenantId);

        QueryWindow window = resolveQueryWindow(start, end);
        List<StatsUsageAggregateRow> rows = queryAggregates(tenantId, groupBy, window.startAt(), window.endExclusive());
        return rows.stream().map(this::toUsageResponse).toList();
    }

    @Override
    public List<CacheHitRateItemResponse> getTenantCacheHitRate(
            Long tenantId,
            LocalDate start,
            LocalDate end,
            CacheHitRateGroupBy groupBy,
            AdminUserContext operator) {
        assertCanReadTenantStats(operator, tenantId);
        requireEnabledTenant(tenantId);

        QueryWindow window = resolveQueryWindow(start, end);
        List<StatsCacheHitAggregateRow> rows = queryCacheHitAggregates(
                tenantId,
                groupBy,
                window.startAt(),
                window.endExclusive());
        return rows.stream()
                .map(this::toCacheHitResponse)
                .sorted(Comparator.comparing(CacheHitRateItemResponse::cacheHitPct).reversed())
                .toList();
    }

    private List<StatsUsageAggregateRow> queryAggregates(
            Long tenantId,
            UsageGroupBy groupBy,
            LocalDateTime startAt,
            LocalDateTime endExclusive) {
        return switch (groupBy) {
            case MODEL -> billingLedgerStatsMapper.aggregateByModel(tenantId, startAt, endExclusive);
            case CHANNEL -> billingLedgerStatsMapper.aggregateByChannel(tenantId, startAt, endExclusive);
            case API_KEY -> billingLedgerStatsMapper.aggregateByApiKey(tenantId, startAt, endExclusive);
            case USER -> billingLedgerStatsMapper.aggregateByUser(tenantId, startAt, endExclusive);
            case DEPARTMENT -> billingLedgerStatsMapper.aggregateByDepartment(tenantId, startAt, endExclusive);
            case DATE -> billingLedgerStatsMapper.aggregateByDate(tenantId, startAt, endExclusive);
            case HOUR -> billingLedgerStatsMapper.aggregateByHour(tenantId, startAt, endExclusive);
        };
    }

    private List<StatsCacheHitAggregateRow> queryCacheHitAggregates(
            Long tenantId,
            CacheHitRateGroupBy groupBy,
            LocalDateTime startAt,
            LocalDateTime endExclusive) {
        return switch (groupBy) {
            case MODEL -> billingLedgerStatsMapper.aggregateCacheHitByModel(tenantId, startAt, endExclusive);
            case USER -> billingLedgerStatsMapper.aggregateCacheHitByUser(tenantId, startAt, endExclusive);
            case DEPARTMENT -> billingLedgerStatsMapper.aggregateCacheHitByDepartment(tenantId, startAt, endExclusive);
        };
    }

    private QueryWindow resolveQueryWindow(LocalDate start, LocalDate end) {
        LocalDate resolvedEnd = end != null ? end : LocalDate.now(ZoneOffset.UTC);
        LocalDate resolvedStart = start != null ? start : resolvedEnd.minusDays(DEFAULT_LOOKBACK_DAYS - 1L);
        if (resolvedStart.isAfter(resolvedEnd)) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "invalid_date_range",
                    "start must be on or before end"
            );
        }
        return new QueryWindow(
                resolvedStart.atStartOfDay(),
                resolvedEnd.plusDays(1).atStartOfDay()
        );
    }

    private UsageStatsItemResponse toUsageResponse(StatsUsageAggregateRow row) {
        long totalTokens = row.getTotalTokens() != null ? row.getTotalTokens() : 0L;
        long costUnits = row.getCostUnits() != null ? row.getCostUnits() : 0L;
        long requests = row.getRequestCount() != null ? row.getRequestCount() : 0L;
        String label = row.getDimensionLabel();
        if (label == null || label.isBlank()) {
            label = row.getDimensionKey();
        }
        return new UsageStatsItemResponse(
                row.getDimensionKey(),
                label,
                totalTokens,
                costUnits,
                CostUnitsConverter.toCny(costUnits),
                requests
        );
    }

    private CacheHitRateItemResponse toCacheHitResponse(StatsCacheHitAggregateRow row) {
        long hit = row.getCacheHitTokens() != null ? row.getCacheHitTokens() : 0L;
        long miss = row.getCacheMissTokens() != null ? row.getCacheMissTokens() : 0L;
        long write = row.getCacheWriteTokens() != null ? row.getCacheWriteTokens() : 0L;
        long totalPrompt = hit + miss + write;
        String label = row.getDimensionLabel();
        if (label == null || label.isBlank()) {
            label = row.getDimensionKey();
        }
        return new CacheHitRateItemResponse(
                row.getDimensionKey(),
                label,
                CacheHitRateCalculator.computeHitPct(hit, miss, write),
                totalPrompt,
                hit,
                miss,
                write
        );
    }

    private void assertCanReadTenantStats(AdminUserContext operator, Long tenantId) {
        if (isSuperAdmin(operator)) {
            return;
        }
        if (isTenantAdmin(operator) && Objects.equals(operator.tenantId(), tenantId)) {
            return;
        }
        throw new AdminException(
                HttpStatus.FORBIDDEN.value(),
                "forbidden",
                "Insufficient permission to view tenant usage stats"
        );
    }

    private void requireEnabledTenant(Long tenantId) {
        Tenant tenant = tenantMapper.selectById(tenantId);
        if (tenant == null || tenant.getStatus() == null
                || tenant.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "tenant_not_found", "Tenant not found or disabled");
        }
    }

    private boolean isSuperAdmin(AdminUserContext operator) {
        return operator != null && AdminRole.SUPER_ADMIN.name().equals(operator.role());
    }

    private boolean isTenantAdmin(AdminUserContext operator) {
        return operator != null && AdminRole.TENANT_ADMIN.name().equals(operator.role());
    }

    private record QueryWindow(LocalDateTime startAt, LocalDateTime endExclusive) {
    }
}
