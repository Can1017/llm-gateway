package com.arkgateway.billing.domain;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;

@JsonIgnoreProperties(ignoreUnknown = true)
public record BillingEvent(
        String eventId,
        String requestId,
        String traceId,
        long tenantId,
        long apiKeyId,
        String apiKeyPrefix,
        Long userId,
        String billingScope,
        long channelId,
        String upstreamProvider,
        String modelName,
        int promptTokens,
        int completionTokens,
        int totalTokens,
        int promptCacheHitTokens,
        int promptCacheMissTokens,
        int promptCacheWriteTokens,
        boolean streaming,
        boolean failover,
        Integer httpStatus,
        String errorCode,
        Long ttfbMs,
        Long durationMs,
        long costUnits,
        long timestamp
) {
}
