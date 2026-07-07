package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.billing.BillingSummaryResponse;
import com.arkgateway.admin.dto.billing.BillingSummaryResponse.BillingSummaryDailyTrendItem;
import com.arkgateway.admin.dto.billing.BillingSummaryResponse.BillingSummaryModelItem;
import com.arkgateway.admin.dto.billing.BillingSummaryResponse.BillingSummaryUserItem;
import com.arkgateway.admin.dto.stats.StatsUsageAggregateRow;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.BillingLedgerStatsMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.BillingSummaryService;
import com.arkgateway.admin.util.CostUnitsConverter;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.ZoneOffset;
import java.util.List;
import java.util.Objects;

@Service
public class BillingSummaryServiceImpl implements BillingSummaryService {

    private static final int DEFAULT_LOOKBACK_DAYS = 7;
    private static final int TOP_LIMIT = 5;

    private final BillingLedgerStatsMapper billingLedgerStatsMapper;
    private final TenantMapper tenantMapper;

    public BillingSummaryServiceImpl(
            BillingLedgerStatsMapper billingLedgerStatsMapper,
            TenantMapper tenantMapper) {
        this.billingLedgerStatsMapper = billingLedgerStatsMapper;
        this.tenantMapper = tenantMapper;
    }

    @Override
    public BillingSummaryResponse getSummary(
            Long tenantId,
            LocalDate start,
            LocalDate end,
            AdminUserContext operator) {
        Long resolvedTenantId = resolveReadableTenantId(operator, tenantId);
        if (resolvedTenantId == null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "tenant_required",
                    "tenant_id is required for billing summary"
            );
        }
        assertCanReadTenantStats(operator, resolvedTenantId);
        requireEnabledTenant(resolvedTenantId);

        QueryWindow window = resolveQueryWindow(start, end);
        LocalDateTime startAt = window.startAt();
        LocalDateTime endExclusive = window.endExclusive();

        List<StatsUsageAggregateRow> byModel = billingLedgerStatsMapper.aggregateByModel(
                resolvedTenantId, startAt, endExclusive);
        List<StatsUsageAggregateRow> byUser = billingLedgerStatsMapper.aggregateByUser(
                resolvedTenantId, startAt, endExclusive);
        List<StatsUsageAggregateRow> byDate = billingLedgerStatsMapper.aggregateByDate(
                resolvedTenantId, startAt, endExclusive);
        List<StatsUsageAggregateRow> byApiKey = billingLedgerStatsMapper.aggregateByApiKey(
                resolvedTenantId, startAt, endExclusive);

        long totalTokens = sumLong(byModel, StatsUsageAggregateRow::getTotalTokens);
        long totalRequests = sumLong(byModel, StatsUsageAggregateRow::getRequestCount);
        long totalCostUnits = sumLong(byModel, StatsUsageAggregateRow::getCostUnits);
        BigDecimal totalCostCny = CostUnitsConverter.toCny(totalCostUnits);

        List<BillingSummaryModelItem> topModels = byModel.stream()
                .limit(TOP_LIMIT)
                .map(row -> toModelItem(row, totalCostUnits))
                .toList();

        List<BillingSummaryUserItem> topUsers = byUser.stream()
                .filter(row -> isBoundUser(row.getDimensionKey()))
                .limit(TOP_LIMIT)
                .map(row -> toUserItem(row, totalCostUnits))
                .toList();

        List<BillingSummaryDailyTrendItem> dailyCostTrend = byDate.stream()
                .map(this::toDailyTrendItem)
                .toList();

        return new BillingSummaryResponse(
                totalCostCny,
                totalTokens,
                totalRequests,
                byApiKey.size(),
                topModels,
                topUsers,
                dailyCostTrend
        );
    }

    private BillingSummaryModelItem toModelItem(StatsUsageAggregateRow row, long totalCostUnits) {
        long costUnits = safeLong(row.getCostUnits());
        String modelName = row.getDimensionLabel();
        if (modelName == null || modelName.isBlank()) {
            modelName = row.getDimensionKey();
        }
        return new BillingSummaryModelItem(
                modelName,
                CostUnitsConverter.toCny(costUnits),
                computeSharePct(costUnits, totalCostUnits)
        );
    }

    private BillingSummaryUserItem toUserItem(StatsUsageAggregateRow row, long totalCostUnits) {
        long costUnits = safeLong(row.getCostUnits());
        String displayName = row.getDimensionLabel();
        if (displayName == null || displayName.isBlank()) {
            displayName = row.getDimensionKey();
        }
        Long userId = parseUserId(row.getDimensionKey());
        return new BillingSummaryUserItem(
                userId,
                displayName,
                CostUnitsConverter.toCny(costUnits),
                computeSharePct(costUnits, totalCostUnits)
        );
    }

    private BillingSummaryDailyTrendItem toDailyTrendItem(StatsUsageAggregateRow row) {
        long costUnits = safeLong(row.getCostUnits());
        return new BillingSummaryDailyTrendItem(
                row.getDimensionKey(),
                CostUnitsConverter.toCny(costUnits),
                safeLong(row.getTotalTokens())
        );
    }

    private double computeSharePct(long itemCostUnits, long totalCostUnits) {
        if (totalCostUnits <= 0 || itemCostUnits <= 0) {
            return 0.0;
        }
        return BigDecimal.valueOf(itemCostUnits * 100.0 / totalCostUnits)
                .setScale(1, RoundingMode.HALF_UP)
                .doubleValue();
    }

    private boolean isBoundUser(String dimensionKey) {
        if (dimensionKey == null || dimensionKey.isBlank() || "0".equals(dimensionKey)) {
            return false;
        }
        return parseUserId(dimensionKey) != null;
    }

    private Long parseUserId(String dimensionKey) {
        try {
            long userId = Long.parseLong(dimensionKey.trim());
            return userId > 0 ? userId : null;
        } catch (NumberFormatException ex) {
            return null;
        }
    }

    private long sumLong(List<StatsUsageAggregateRow> rows, java.util.function.Function<StatsUsageAggregateRow, Long> getter) {
        return rows.stream().mapToLong(row -> safeLong(getter.apply(row))).sum();
    }

    private long safeLong(Long value) {
        return value != null ? value : 0L;
    }

    private Long resolveReadableTenantId(AdminUserContext operator, Long queryTenantId) {
        if (isTenantAdmin(operator)) {
            assertTenantAdminBound(operator);
            if (queryTenantId != null && !Objects.equals(queryTenantId, operator.tenantId())) {
                throw new AdminException(
                        HttpStatus.FORBIDDEN.value(),
                        "forbidden",
                        "TENANT_ADMIN can only query billing summary in the bound tenant"
                );
            }
            return operator.tenantId();
        }
        return queryTenantId;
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
                "Insufficient permission to view billing summary"
        );
    }

    private void assertTenantAdminBound(AdminUserContext operator) {
        if (operator.tenantId() == null) {
            throw new AdminException(
                    HttpStatus.FORBIDDEN.value(),
                    "tenant_not_bound",
                    "TENANT_ADMIN is not bound to a tenant"
            );
        }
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

    private record QueryWindow(LocalDateTime startAt, LocalDateTime endExclusive) {
    }
}
