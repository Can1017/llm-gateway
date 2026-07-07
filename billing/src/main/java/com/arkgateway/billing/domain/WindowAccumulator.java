package com.arkgateway.billing.domain;

import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;

public class WindowAccumulator {

    private final AtomicLong promptCacheHitTokens = new AtomicLong();
    private final AtomicLong promptCacheMissTokens = new AtomicLong();
    private final AtomicLong promptCacheWriteTokens = new AtomicLong();
    private final AtomicLong completionTokens = new AtomicLong();
    private final AtomicLong requestCount = new AtomicLong();
    private final Set<String> eventIds = ConcurrentHashMap.newKeySet(64);

    private volatile String billingScope;
    private volatile Long balanceUserId;
    private volatile long lastEventMillis = System.currentTimeMillis();

    public boolean accumulate(BillingEvent event) {
        if (event == null || event.eventId() == null || event.eventId().isBlank()) {
            return false;
        }
        if (!eventIds.add(event.eventId())) {
            return false;
        }

        if (billingScope == null) {
            billingScope = event.billingScope();
        }
        if (balanceUserId == null && event.userId() != null) {
            balanceUserId = event.userId();
        }

        promptCacheHitTokens.addAndGet(Math.max(0, event.promptCacheHitTokens()));
        promptCacheMissTokens.addAndGet(Math.max(0, event.promptCacheMissTokens()));
        promptCacheWriteTokens.addAndGet(Math.max(0, event.promptCacheWriteTokens()));
        completionTokens.addAndGet(Math.max(0, event.completionTokens()));
        requestCount.incrementAndGet();
        lastEventMillis = System.currentTimeMillis();
        return true;
    }

    public AccumulatorSnapshot snapshotAndReset() {
        return new AccumulatorSnapshot(
                promptCacheHitTokens.getAndSet(0),
                promptCacheMissTokens.getAndSet(0),
                promptCacheWriteTokens.getAndSet(0),
                completionTokens.getAndSet(0),
                requestCount.getAndSet(0),
                Set.copyOf(eventIds),
                billingScope,
                balanceUserId
        );
    }

    public long getLastEventMillis() {
        return lastEventMillis;
    }

    public record AccumulatorSnapshot(
            long promptCacheHitTokens,
            long promptCacheMissTokens,
            long promptCacheWriteTokens,
            long completionTokens,
            long requestCount,
            Set<String> eventIds,
            String billingScope,
            Long balanceUserId
    ) {
        public long totalPromptTokens() {
            return promptCacheHitTokens + promptCacheMissTokens + promptCacheWriteTokens;
        }

        public long totalTokens() {
            return totalPromptTokens() + completionTokens;
        }
    }
}
