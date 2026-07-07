package com.arkgateway.billing.domain;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;

@JsonIgnoreProperties(ignoreUnknown = true)
public record BillingEvent(
        String eventId,
        String requestId,
        String traceId,
        long tenantId,
        long apiKeyId,
        Long userId,
        String billingScope,
        long channelId,
        String modelName,
        int promptTokens,
        int completionTokens,
        int totalTokens,
        int promptCacheHitTokens,
        int promptCacheMissTokens,
        int promptCacheWriteTokens,
        boolean failover,
        long costUnits,
        long timestamp
) {
}
