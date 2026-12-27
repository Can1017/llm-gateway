package com.arkgateway.billing.domain;

import java.util.List;
import java.util.Map;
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
    private final Map<String, BillingEvent> events = new ConcurrentHashMap<>(64);

    private volatile String billingScope;
    private volatile Long balanceUserId;
    private volatile long lastEventMillis = System.currentTimeMillis();

    public synchronized boolean accumulate(BillingEvent event) {
        if (event == null || event.eventId() == null || event.eventId().isBlank()) {
            return false;
        }
        if (!eventIds.add(event.eventId())) {
            return false;
        }
        events.put(event.eventId(), event);

        if (billingScope == null) {
            billingScope = event.billingScope();
        }
        if (balanceUserId == null && event.userId() != null) {
            balanceUserId = event.userId();
        }

        promptCacheHitTokens.addAndGet(Math.max(0, event.promptCacheHitTokens()));
        promptCacheMissTokens.addAndGet(event.effectivePromptCacheMissTokens());
        promptCacheWriteTokens.addAndGet(Math.max(0, event.promptCacheWriteTokens()));
        completionTokens.addAndGet(event.safeCompletionTokens());
        requestCount.incrementAndGet();
        lastEventMillis = System.currentTimeMillis();
        return true;
    }

    public synchronized AccumulatorSnapshot snapshotAndReset() {
        List<BillingEvent> copiedEvents = List.copyOf(events.values());
        Set<String> copiedIds = Set.copyOf(eventIds);
        events.clear();
        eventIds.clear();
        long hit = promptCacheHitTokens.getAndSet(0);
        long miss = promptCacheMissTokens.getAndSet(0);
        long write = promptCacheWriteTokens.getAndSet(0);
        long completion = completionTokens.getAndSet(0);
        long count = requestCount.getAndSet(0);
        String scope = billingScope;
        Long userId = balanceUserId;
        billingScope = null;
        balanceUserId = null;
        return new AccumulatorSnapshot(
                hit,
                miss,
                write,
                completion,
                count,
                copiedIds,
                scope,
                userId,
                copiedEvents
        );
    }

    public synchronized AccumulatorSnapshot snapshot() {
        return new AccumulatorSnapshot(
                promptCacheHitTokens.get(),
                promptCacheMissTokens.get(),
                promptCacheWriteTokens.get(),
                completionTokens.get(),
                requestCount.get(),
                Set.copyOf(eventIds),
                billingScope,
                balanceUserId,
                List.copyOf(events.values())
        );
    }

    /**
     * Merges a failed snapshot back into this accumulator and returns the exact number of newly
     * added events so caller pending counters stay consistent when duplicates overlapped.
     */
    public synchronized int mergeSnapshot(AccumulatorSnapshot snapshot) {
        if (snapshot == null || snapshot.requestCount() <= 0) {
            return 0;
        }
        if (snapshot.events() != null && !snapshot.events().isEmpty()) {
            int added = 0;
            for (BillingEvent event : snapshot.events()) {
                if (accumulate(event)) {
                    added++;
                }
            }
            return added;
        }
        int added = 0;
        if (snapshot.eventIds() != null && !snapshot.eventIds().isEmpty()) {
            for (String id : snapshot.eventIds()) {
                if (eventIds.add(id)) {
                    added++;
                }
            }
            if (added == 0) {
                return 0;
            }
        } else {
            added = (int) Math.max(0, snapshot.requestCount());
        }
        promptCacheHitTokens.addAndGet(Math.max(0, snapshot.promptCacheHitTokens()));
        promptCacheMissTokens.addAndGet(Math.max(0, snapshot.promptCacheMissTokens()));
        promptCacheWriteTokens.addAndGet(Math.max(0, snapshot.promptCacheWriteTokens()));
        completionTokens.addAndGet(Math.max(0, snapshot.completionTokens()));
        requestCount.addAndGet(added);
        if (billingScope == null) {
            billingScope = snapshot.billingScope();
        }
        if (balanceUserId == null) {
            balanceUserId = snapshot.balanceUserId();
        }
        lastEventMillis = System.currentTimeMillis();
        return added;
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
            Long balanceUserId,
            List<BillingEvent> events
    ) {
        public AccumulatorSnapshot(
                long promptCacheHitTokens,
                long promptCacheMissTokens,
                long promptCacheWriteTokens,
                long completionTokens,
                long requestCount,
                Set<String> eventIds,
                String billingScope,
                Long balanceUserId
        ) {
            this(promptCacheHitTokens, promptCacheMissTokens, promptCacheWriteTokens,
                    completionTokens, requestCount, eventIds, billingScope, balanceUserId, List.of());
        }

        public long totalPromptTokens() {
            return promptCacheHitTokens + promptCacheMissTokens + promptCacheWriteTokens;
        }

        public long totalTokens() {
            return totalPromptTokens() + completionTokens;
        }
    }
}
