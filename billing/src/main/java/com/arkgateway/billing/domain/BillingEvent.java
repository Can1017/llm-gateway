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
        Integer promptTokens,
        Integer completionTokens,
        Integer totalTokens,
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
        long timestamp,
        String usageStatus,
        String usageReason,
        String billingState,
        Boolean responseComplete,
        Boolean usageDetailComplete
) {
    // Older producers may omit the total. Only derive a missing total, never
    // overwrite an explicit zero. Keep invalid messages readable for audit.
    public BillingEvent {
        if (totalTokens == null) {
            long sum = (promptTokens == null ? 0L : promptTokens.longValue())
                    + (completionTokens == null ? 0L : completionTokens.longValue());
            totalTokens = sum >= 0 && sum <= Integer.MAX_VALUE ? (int) sum : 0;
        }
    }

    /**
     * Backward-compatible 25-arg constructor for legacy callers and tests.
     */
    public BillingEvent(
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
        this(
                eventId, requestId, traceId, tenantId, apiKeyId, apiKeyPrefix, userId,
                billingScope, channelId, upstreamProvider, modelName, promptTokens,
                completionTokens, totalTokens, promptCacheHitTokens, promptCacheMissTokens,
                promptCacheWriteTokens, streaming, failover, httpStatus, errorCode,
                ttfbMs, durationMs, costUnits, timestamp, null, null, null, null, null
        );
    }

    /**
     * Backward-compatible 29-arg constructor for Phase 2 / Round 1 callers and tests.
     */
    public BillingEvent(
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
            long timestamp,
            String usageStatus,
            String usageReason,
            String billingState,
            Boolean responseComplete
    ) {
        this(
                eventId, requestId, traceId, tenantId, apiKeyId, apiKeyPrefix, userId,
                billingScope, channelId, upstreamProvider, modelName, promptTokens,
                completionTokens, totalTokens, promptCacheHitTokens, promptCacheMissTokens,
                promptCacheWriteTokens, streaming, failover, httpStatus, errorCode,
                ttfbMs, durationMs, costUnits, timestamp, usageStatus, usageReason,
                billingState, responseComplete, null
        );
    }

    public int safePromptTokens() {
        return promptTokens == null ? 0 : Math.max(0, promptTokens);
    }

    public int safeCompletionTokens() {
        return completionTokens == null ? 0 : Math.max(0, completionTokens);
    }

    public boolean isLegacyFormat() {
        return billingState == null
                && usageStatus == null
                && usageReason == null
                && responseComplete == null
                && usageDetailComplete == null;
    }

    public boolean hasPricingBreakdownMissing() {
        if (Boolean.FALSE.equals(usageDetailComplete)) {
            return true;
        }
        if (promptTokens == null && completionTokens == null) {
            return true;
        }
        if (!isLegacyFormat() && (promptTokens == null || completionTokens == null)) {
            return true;
        }
        // Validate the reported values before safe* accessors can mask negatives.
        if ((promptTokens != null && promptTokens < 0) || (completionTokens != null && completionTokens < 0)
                || promptCacheHitTokens < 0 || promptCacheMissTokens < 0 || promptCacheWriteTokens < 0) {
            return true;
        }
        long prompt = safePromptTokens();
        long categorized = (long) promptCacheHitTokens + promptCacheMissTokens + promptCacheWriteTokens;
        return categorized > prompt || prompt + safeCompletionTokens() != totalTokens;
    }

    /**
     * Legacy 25-arg messages (where ALL Phase 2 fields are null) remain billable if breakdown is valid.
     * Any message carrying any Phase 2 field (including usageReason) must satisfy
     * ready_for_billing + known + responseComplete=true and have complete pricing breakdown.
     */
    public boolean isBillable() {
        if (hasPricingBreakdownMissing()) {
            return false;
        }
        if (isLegacyFormat()) {
            return true;
        }
        return "ready_for_billing".equalsIgnoreCase(billingState)
                && "known".equalsIgnoreCase(usageStatus)
                && Boolean.TRUE.equals(responseComplete);
    }

    /**
     * Ensure unsplit promptTokens (when providers omit cache breakdown fields) are billed at standard
     * cache-miss input pricing instead of silently dropping prompt cost to zero.
     */
    public long effectivePromptCacheMissTokens() {
        long hit = Math.max(0, promptCacheHitTokens);
        long miss = Math.max(0, promptCacheMissTokens);
        long write = Math.max(0, promptCacheWriteTokens);
        long prompt = safePromptTokens();
        long categorized = hit + miss + write;
        if (prompt > categorized) {
            return miss + (prompt - categorized);
        }
        return miss;
    }
}
