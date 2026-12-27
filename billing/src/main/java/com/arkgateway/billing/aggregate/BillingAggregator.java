package com.arkgateway.billing.aggregate;

import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.locks.ReentrantLock;

import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.apache.kafka.common.TopicPartition;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

import com.arkgateway.billing.config.BillingProperties;
import com.arkgateway.billing.domain.AggregateKey;
import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.domain.BillingTime;
import com.arkgateway.billing.domain.WindowAccumulator;
import com.arkgateway.billing.kafka.BillingOffsetTracker;
import com.arkgateway.billing.service.BillingFlushService;

@Component
public class BillingAggregator {

    private static final Logger log = LoggerFactory.getLogger(BillingAggregator.class);

    private final BillingProperties properties;
    private final BillingFlushService flushService;
    private final BillingOffsetTracker offsetTracker;
    private final RequestLogBuffer requestLogBuffer;
    private final ReentrantLock batchLock = new ReentrantLock();
    private final Object flushLock = new Object();
    private final AtomicLong pendingEvents = new AtomicLong();
    private ActiveBatch activeBatch = new ActiveBatch();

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
        return accumulate(event, null);
    }

    public boolean accumulate(BillingEvent event, ConsumerRecord<?, ?> record) {
        AggregateKey key = new AggregateKey(
                event.tenantId(),
                event.apiKeyId(),
                event.modelName(),
                event.channelId(),
                BillingTime.dateHourUtc(event.timestamp())
        );

        boolean added;
        boolean shouldFlush;
        batchLock.lock();
        try {
            WindowAccumulator accumulator = activeBatch.map.computeIfAbsent(key, ignored -> new WindowAccumulator());
            added = accumulator.accumulate(event);
            if (added) {
                pendingEvents.incrementAndGet();
            } else {
                log.debug("skip duplicate billing event eventId={}", event.eventId());
            }
            requestLogBuffer.offer(event);
            recordOffsetLocked(record);
            shouldFlush = shouldFlushByCapacityLocked();
        } finally {
            batchLock.unlock();
        }

        if (shouldFlush) {
            flushAll("capacity-threshold");
        }
        return added;
    }

    public void recordAuditOnly(BillingEvent event) {
        recordAuditOnly(event, null);
    }

    public void recordAuditOnly(BillingEvent event, ConsumerRecord<?, ?> record) {
        if (event == null && record == null) {
            return;
        }
        boolean shouldFlush;
        batchLock.lock();
        try {
            if (event != null) {
                requestLogBuffer.offer(event);
            }
            recordOffsetLocked(record);
            if (event == null && record != null) {
                activeBatch.hasOffsetOnly = true;
                activeBatch.lastOffsetOnlyMillis = System.currentTimeMillis();
            }
            shouldFlush = shouldFlushByCapacityLocked();
        } finally {
            batchLock.unlock();
        }

        if (shouldFlush) {
            flushAll("capacity-threshold");
        }
    }

    public void recordSkippedOffset(ConsumerRecord<?, ?> record, String reason) {
        if (record == null) {
            return;
        }
        batchLock.lock();
        try {
            recordOffsetLocked(record);
            activeBatch.hasOffsetOnly = true;
            activeBatch.lastOffsetOnlyMillis = System.currentTimeMillis();
            log.warn("recorded skipped kafka record offset for isolation reason={} topic={} partition={} offset={}",
                    reason, record.topic(), record.partition(), record.offset());
        } finally {
            batchLock.unlock();
        }
    }

    public void flushAll(String reason) {
        synchronized (flushLock) {
            ActiveBatch sealedBatch;
            List<BillingEvent> requestLogEvents;
            Map<TopicPartition, Long> batchOffsets;
            long snapshotEventCount;

            batchLock.lock();
            try {
                sealedBatch = activeBatch;
                activeBatch = new ActiveBatch();
                requestLogEvents = requestLogBuffer.drain();
                snapshotEventCount = countEvents(sealedBatch.map);
                pendingEvents.updateAndGet(current -> Math.max(0, current - snapshotEventCount));
                batchOffsets = Map.copyOf(sealedBatch.offsets);
            } finally {
                batchLock.unlock();
            }

            if (sealedBatch.map.isEmpty() && requestLogEvents.isEmpty() && batchOffsets.isEmpty()) {
                return;
            }
            log.info("billing flush triggered reason={} keys={} requestLogs={} offsetPartitions={}",
                    reason, sealedBatch.map.size(), requestLogEvents.size(), batchOffsets.size());
            try {
                flushService.flushSnapshot(sealedBatch.map, requestLogEvents, batchOffsets);
            } catch (RuntimeException ex) {
                restoreFailedSnapshot(sealedBatch.map, requestLogEvents, batchOffsets);
                log.error("billing flush failed and snapshot restored reason={} keys={} requestLogs={} offsetPartitions={}",
                        reason, sealedBatch.map.size(), requestLogEvents.size(), batchOffsets.size(), ex);
            }
        }
    }

    public void flushIfStale() {
        boolean stale;
        batchLock.lock();
        try {
            long maxIdleMillis = properties.getAggregate().getMaxIdleMillis();
            long now = System.currentTimeMillis();
            boolean requestLogStale = requestLogBuffer.isStale(maxIdleMillis);
            boolean billingStale = !activeBatch.map.isEmpty() && activeBatch.map.values().stream()
                    .anyMatch(acc -> now - acc.getLastEventMillis() >= maxIdleMillis);
            boolean offsetOnlyStale = activeBatch.hasOffsetOnly && !activeBatch.offsets.isEmpty()
                    && now - activeBatch.lastOffsetOnlyMillis >= maxIdleMillis;
            stale = billingStale || requestLogStale || offsetOnlyStale;
        } finally {
            batchLock.unlock();
        }
        if (stale) {
            flushAll("idle-timeout");
        }
    }

    public int activeKeyCount() {
        batchLock.lock();
        try {
            return activeBatch.map.size();
        } finally {
            batchLock.unlock();
        }
    }

    public long pendingEventCount() {
        return pendingEvents.get();
    }

    private void recordOffsetLocked(ConsumerRecord<?, ?> record) {
        if (record == null) {
            return;
        }
        TopicPartition partition = new TopicPartition(record.topic(), record.partition());
        activeBatch.offsets.merge(partition, record.offset() + 1, Math::max);
        offsetTracker.record(record);
    }

    private boolean shouldFlushByCapacityLocked() {
        BillingProperties.Aggregate aggregate = properties.getAggregate();
        return activeBatch.map.size() >= aggregate.getMaxKeys()
                || pendingEvents.get() >= aggregate.getMaxPendingEvents()
                || requestLogBuffer.size() >= aggregate.getMaxPendingEvents();
    }

    private void restoreFailedSnapshot(
            ConcurrentHashMap<AggregateKey, WindowAccumulator> snapshot,
            List<BillingEvent> requestLogEvents,
            Map<TopicPartition, Long> batchOffsets
    ) {
        batchLock.lock();
        try {
            long actuallyRestored = 0;
            for (Map.Entry<AggregateKey, WindowAccumulator> entry : snapshot.entrySet()) {
                WindowAccumulator.AccumulatorSnapshot failedSnapshot = entry.getValue().snapshot();
                if (failedSnapshot.requestCount() <= 0) {
                    continue;
                }
                WindowAccumulator current = activeBatch.map.get(entry.getKey());
                if (current == null) {
                    activeBatch.map.put(entry.getKey(), entry.getValue());
                    actuallyRestored += failedSnapshot.requestCount();
                } else {
                    actuallyRestored += current.mergeSnapshot(failedSnapshot);
                }
            }
            if (actuallyRestored > 0) {
                pendingEvents.addAndGet(actuallyRestored);
            }
            requestLogBuffer.offerAll(requestLogEvents);
            if (!batchOffsets.isEmpty()) {
                batchOffsets.forEach((partition, offset) ->
                        activeBatch.offsets.merge(partition, offset, Math::max));
                if (activeBatch.map.isEmpty() && requestLogBuffer.size() == 0) {
                    activeBatch.hasOffsetOnly = true;
                    activeBatch.lastOffsetOnlyMillis = System.currentTimeMillis();
                }
            }
        } finally {
            batchLock.unlock();
        }
    }

    private long countEvents(ConcurrentHashMap<AggregateKey, WindowAccumulator> snapshot) {
        return snapshot.values().stream()
                .map(WindowAccumulator::snapshot)
                .mapToLong(WindowAccumulator.AccumulatorSnapshot::requestCount)
                .sum();
    }

    private static final class ActiveBatch {
        private final ConcurrentHashMap<AggregateKey, WindowAccumulator> map = new ConcurrentHashMap<>();
        private final Map<TopicPartition, Long> offsets = new HashMap<>();
        private boolean hasOffsetOnly;
        private long lastOffsetOnlyMillis;
    }
}
