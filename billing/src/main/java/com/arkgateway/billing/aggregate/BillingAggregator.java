package com.arkgateway.billing.aggregate;

import com.arkgateway.billing.config.BillingProperties;
import com.arkgateway.billing.domain.AggregateKey;
import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.domain.BillingTime;
import com.arkgateway.billing.domain.WindowAccumulator;
import com.arkgateway.billing.kafka.BillingOffsetTracker;
import com.arkgateway.billing.service.BillingFlushService;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicReference;

@Component
public class BillingAggregator {

    private static final Logger log = LoggerFactory.getLogger(BillingAggregator.class);

    private final BillingProperties properties;
    private final BillingFlushService flushService;
    private final BillingOffsetTracker offsetTracker;
    private final RequestLogBuffer requestLogBuffer;
    private final AtomicReference<ConcurrentHashMap<AggregateKey, WindowAccumulator>> activeMap =
            new AtomicReference<>(new ConcurrentHashMap<>());
    private final AtomicLong pendingEvents = new AtomicLong();

    public BillingAggregator(
            BillingProperties properties,
            BillingFlushService flushService,
            BillingOffsetTracker offsetTracker,
            RequestLogBuffer requestLogBuffer
    ) {
        this.properties = properties;
        this.flushService = flushService;
        this.offsetTracker = offsetTracker;
        this.requestLogBuffer = requestLogBuffer;
    }

    public boolean accumulate(BillingEvent event) {
        AggregateKey key = new AggregateKey(
                event.tenantId(),
                event.apiKeyId(),
                event.modelName(),
                event.channelId(),
                BillingTime.dateHourUtc(event.timestamp())
        );

        ConcurrentHashMap<AggregateKey, WindowAccumulator> map = activeMap.get();
        WindowAccumulator accumulator = map.computeIfAbsent(key, ignored -> new WindowAccumulator());
        if (!accumulator.accumulate(event)) {
            log.debug("skip duplicate billing event eventId={}", event.eventId());
            return false;
        }
        requestLogBuffer.offer(event);

        long pending = pendingEvents.incrementAndGet();
        maybeFlushByCapacity(map.size(), pending);
        return true;
    }

    public synchronized void flushAll(String reason) {
        ConcurrentHashMap<AggregateKey, WindowAccumulator> snapshot = activeMap.getAndSet(new ConcurrentHashMap<>());
        List<BillingEvent> requestLogEvents = requestLogBuffer.drain();
        long snapshotEventCount = countEvents(snapshot);
        pendingEvents.updateAndGet(current -> Math.max(0, current - snapshotEventCount));
        if (snapshot.isEmpty() && requestLogEvents.isEmpty()) {
            return;
        }
        log.info("billing flush triggered reason={} keys={} requestLogs={}",
                reason, snapshot.size(), requestLogEvents.size());
        var offsetsSnapshot = offsetTracker.snapshotPending();
        try {
            flushService.flushSnapshot(snapshot, requestLogEvents, offsetsSnapshot);
        } catch (RuntimeException ex) {
            restoreFailedSnapshot(snapshot, requestLogEvents, snapshotEventCount);
            log.error("billing flush failed and snapshot restored reason={} keys={} requestLogs={}",
                    reason, snapshot.size(), requestLogEvents.size(), ex);
        }
    }

    public void flushIfStale() {
        long maxIdleMillis = properties.getAggregate().getMaxIdleMillis();
        boolean requestLogStale = requestLogBuffer.isStale(maxIdleMillis);
        ConcurrentHashMap<AggregateKey, WindowAccumulator> map = activeMap.get();
        if (map.isEmpty()) {
            if (requestLogStale) {
                flushAll("idle-timeout");
            }
            return;
        }

        long now = System.currentTimeMillis();
        boolean billingStale = map.values().stream()
                .anyMatch(acc -> now - acc.getLastEventMillis() >= maxIdleMillis);
        if (billingStale || requestLogStale) {
            flushAll("idle-timeout");
        }
    }

    public int activeKeyCount() {
        return activeMap.get().size();
    }

    public long pendingEventCount() {
        return pendingEvents.get();
    }

    private void maybeFlushByCapacity(int keyCount, long pending) {
        BillingProperties.Aggregate aggregate = properties.getAggregate();
        if (keyCount >= aggregate.getMaxKeys()
                || pending >= aggregate.getMaxPendingEvents()
                || requestLogBuffer.size() >= aggregate.getMaxPendingEvents()) {
            flushAll("capacity-threshold");
        }
    }

    private void restoreFailedSnapshot(
            ConcurrentHashMap<AggregateKey, WindowAccumulator> snapshot,
            List<BillingEvent> requestLogEvents,
            long snapshotEventCount
    ) {
        for (Map.Entry<AggregateKey, WindowAccumulator> entry : snapshot.entrySet()) {
            WindowAccumulator.AccumulatorSnapshot failedSnapshot = entry.getValue().snapshot();
            if (failedSnapshot.requestCount() <= 0) {
                continue;
            }
            activeMap.get().merge(entry.getKey(), entry.getValue(), (current, failed) -> {
                current.mergeSnapshot(failedSnapshot);
                return current;
            });
        }
        pendingEvents.addAndGet(snapshotEventCount);
        requestLogBuffer.offerAll(requestLogEvents);
    }

    private long countEvents(ConcurrentHashMap<AggregateKey, WindowAccumulator> snapshot) {
        return snapshot.values().stream()
                .map(WindowAccumulator::snapshot)
                .mapToLong(WindowAccumulator.AccumulatorSnapshot::requestCount)
                .sum();
    }
}
