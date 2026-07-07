package com.arkgateway.admin.mapper;

import com.arkgateway.admin.dto.stats.StatsUsageAggregateRow;
import com.arkgateway.admin.dto.stats.StatsCacheHitAggregateRow;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;

import java.time.LocalDateTime;
import java.util.List;

@Mapper
public interface BillingLedgerStatsMapper {

    List<StatsUsageAggregateRow> aggregateByModel(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);

    List<StatsUsageAggregateRow> aggregateByChannel(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);

    List<StatsUsageAggregateRow> aggregateByApiKey(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);

    List<StatsUsageAggregateRow> aggregateByUser(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);

    List<StatsUsageAggregateRow> aggregateByDepartment(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);

    List<StatsUsageAggregateRow> aggregateByDate(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);

    List<StatsUsageAggregateRow> aggregateByHour(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);

    List<StatsCacheHitAggregateRow> aggregateCacheHitByModel(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);

    List<StatsCacheHitAggregateRow> aggregateCacheHitByUser(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);

    List<StatsCacheHitAggregateRow> aggregateCacheHitByDepartment(
            @Param("tenantId") Long tenantId,
            @Param("startAt") LocalDateTime startAt,
            @Param("endExclusive") LocalDateTime endExclusive);
}
