package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.requestlog.RequestLogQuery;
import com.arkgateway.admin.dto.requestlog.RequestLogResponse;
import com.arkgateway.admin.entity.Channel;
import com.arkgateway.admin.entity.RequestLog;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.ChannelMapper;
import com.arkgateway.admin.mapper.RequestLogMapper;
import com.arkgateway.admin.service.RequestLogService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.time.LocalDateTime;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.stream.Collectors;

@Service
public class RequestLogServiceImpl implements RequestLogService {

    private static final int DEFAULT_LOOKBACK_DAYS = 7;

    private final RequestLogMapper requestLogMapper;
    private final ChannelMapper channelMapper;

    public RequestLogServiceImpl(RequestLogMapper requestLogMapper, ChannelMapper channelMapper) {
        this.requestLogMapper = requestLogMapper;
        this.channelMapper = channelMapper;
    }

    @Override
    public PageResult<RequestLogResponse> list(RequestLogQuery query, AdminUserContext operator) {
        Long tenantId = resolveReadableTenantId(operator, query.tenantId());
        QueryWindow window = resolveQueryWindow(query.start(), query.end());

        LambdaQueryWrapper<RequestLog> wrapper = buildFilterWrapper(
                tenantId,
                query.apiKeyId(),
                query.model(),
                query.status(),
                window.startAt(),
                window.endAt());

        Page<RequestLog> page = requestLogMapper.selectPage(new Page<>(query.page(), query.pageSize()), wrapper);
        Map<Long, String> channelNames = loadChannelNames(page.getRecords());
        List<RequestLogResponse> records = page.getRecords().stream()
                .map(log -> toResponse(log, channelNames))
                .toList();

        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    public RequestLogResponse getByTraceId(String traceId, AdminUserContext operator) {
        if (!StringUtils.hasText(traceId)) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "trace_id_required", "traceId is required");
        }

        RequestLog log = requestLogMapper.selectOne(new LambdaQueryWrapper<RequestLog>()
                .eq(RequestLog::getTraceId, traceId.trim()));
        if (log == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "request_log_not_found", "Request log not found");
        }

        assertCanAccessTenant(operator, log.getTenantId());
        Map<Long, String> channelNames = loadChannelNames(List.of(log));
        return toResponse(log, channelNames);
    }

    private LambdaQueryWrapper<RequestLog> buildFilterWrapper(
            Long tenantId,
            Long apiKeyId,
            String model,
            Integer status,
            LocalDateTime startAt,
            LocalDateTime endAt) {
        LambdaQueryWrapper<RequestLog> wrapper = new LambdaQueryWrapper<>();
        if (tenantId != null) {
            wrapper.eq(RequestLog::getTenantId, tenantId);
        }
        if (apiKeyId != null) {
            wrapper.eq(RequestLog::getApiKeyId, apiKeyId);
        }
        if (StringUtils.hasText(model)) {
            wrapper.eq(RequestLog::getModelName, model.trim());
        }
        if (status != null) {
            wrapper.eq(RequestLog::getHttpStatus, status);
        }
        wrapper.ge(RequestLog::getCreatedAt, startAt);
        wrapper.le(RequestLog::getCreatedAt, endAt);
        wrapper.orderByDesc(RequestLog::getCreatedAt);
        return wrapper;
    }

    private Map<Long, String> loadChannelNames(List<RequestLog> logs) {
        Set<Long> channelIds = logs.stream()
                .map(RequestLog::getChannelId)
                .filter(Objects::nonNull)
                .collect(Collectors.toSet());
        if (channelIds.isEmpty()) {
            return Collections.emptyMap();
        }
        return channelMapper.selectBatchIds(channelIds).stream()
                .collect(Collectors.toMap(Channel::getId, Channel::getName, (left, right) -> left));
    }

    private RequestLogResponse toResponse(RequestLog log, Map<Long, String> channelNames) {
        Long channelId = log.getChannelId();
        String channelName = channelId != null ? channelNames.get(channelId) : null;

        return new RequestLogResponse(
                log.getTraceId(),
                log.getApiKeyId(),
                log.getApiKeyPrefix(),
                log.getModelName(),
                channelId,
                channelName,
                log.getUpstreamProvider(),
                log.getStream() != null && log.getStream() == 1,
                log.getFailover() != null && log.getFailover() == 1,
                new RequestLogResponse.RequestLogTokens(
                        safeInt(log.getPromptTokens()),
                        safeInt(log.getCompletionTokens()),
                        safeInt(log.getTotalTokens())
                ),
                log.getHttpStatus(),
                log.getErrorCode(),
                log.getTtfbMs(),
                log.getDurationMs(),
                log.getCreatedAt()
        );
    }

    private int safeInt(Integer value) {
        return value != null ? value : 0;
    }

    private Long resolveReadableTenantId(AdminUserContext operator, Long queryTenantId) {
        if (isTenantAdmin(operator)) {
            assertTenantAdminBound(operator);
            if (queryTenantId != null && !Objects.equals(queryTenantId, operator.tenantId())) {
                throw new AdminException(
                        HttpStatus.FORBIDDEN.value(),
                        "forbidden",
                        "TENANT_ADMIN can only query request logs in the bound tenant"
                );
            }
            return operator.tenantId();
        }
        return queryTenantId;
    }

    private void assertCanAccessTenant(AdminUserContext operator, Long tenantId) {
        if (!isTenantAdmin(operator)) {
            return;
        }
        assertTenantAdminBound(operator);
        if (!Objects.equals(operator.tenantId(), tenantId)) {
            throw new AdminException(
                    HttpStatus.FORBIDDEN.value(),
                    "forbidden",
                    "TENANT_ADMIN can only view request logs in the bound tenant"
            );
        }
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

    private boolean isTenantAdmin(AdminUserContext operator) {
        return operator != null && AdminRole.TENANT_ADMIN.name().equals(operator.role());
    }

    private QueryWindow resolveQueryWindow(LocalDateTime start, LocalDateTime end) {
        LocalDateTime resolvedEnd = end != null ? end : LocalDateTime.now();
        LocalDateTime resolvedStart = start != null ? start : resolvedEnd.minusDays(DEFAULT_LOOKBACK_DAYS);
        if (resolvedStart.isAfter(resolvedEnd)) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "invalid_date_range",
                    "start must be on or before end"
            );
        }
        return new QueryWindow(resolvedStart, resolvedEnd);
    }

    private record QueryWindow(LocalDateTime startAt, LocalDateTime endAt) {
    }
}
