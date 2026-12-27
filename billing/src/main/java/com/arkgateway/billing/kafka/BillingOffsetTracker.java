package com.arkgateway.billing.kafka;

import org.apache.kafka.clients.consumer.Consumer;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.apache.kafka.clients.consumer.OffsetAndMetadata;
import org.apache.kafka.common.TopicPartition;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/**
 * Tracks consumed offsets and commits them only on the Kafka listener thread.
 * KafkaConsumer is not thread-safe; flush/scheduler threads must never call commitSync.
 */
@Component
public class BillingOffsetTracker {

    private static final Logger log = LoggerFactory.getLogger(BillingOffsetTracker.class);

    private final ConcurrentHashMap<TopicPartition, Long> pendingOffsets = new ConcurrentHashMap<>();
    private final Map<TopicPartition, Long> requestedCommit = new HashMap<>();

    public void record(ConsumerRecord<?, ?> record) {
        TopicPartition partition = new TopicPartition(record.topic(), record.partition());
        pendingOffsets.merge(partition, record.offset() + 1, Math::max);
    }

    public Map<TopicPartition, Long> snapshotPending() {
        return Map.copyOf(pendingOffsets);
    }

    /**
     * Called from flush/shutdown threads after a successful billing flush.
     * Merges monotonically so concurrent/older requests never roll back higher committed targets.
     */
    public synchronized void requestCommit(Map<TopicPartition, Long> offsets) {
        if (offsets == null || offsets.isEmpty()) {
            return;
        }
        offsets.forEach((partition, offset) -> {
            if (partition != null && offset != null) {
                requestedCommit.merge(partition, offset, Math::max);
            }
        });
        log.debug("requested kafka offset commit partitions={}", offsets.size());
    }

    /**
     * Must run on the Kafka listener thread only.
     * Keeps pending commit targets intact if commitSync fails so subsequent idle/poll retries.
     */
    public void tryCommitOnConsumerThread(Consumer<?, ?> consumer) {
        Map<TopicPartition, Long> toCommit;
        synchronized (this) {
            if (requestedCommit.isEmpty()) {
                return;
            }
            toCommit = Map.copyOf(requestedCommit);
        }

        Map<TopicPartition, OffsetAndMetadata> commits = new HashMap<>();
        toCommit.forEach((partition, offset) -> commits.put(partition, new OffsetAndMetadata(offset)));
        consumer.commitSync(commits);

        synchronized (this) {
            toCommit.forEach((partition, committedOffset) ->
                    requestedCommit.computeIfPresent(partition,
                            (ignored, current) -> current <= committedOffset ? null : current));
        }
        log.info("committed kafka offsets partitions={}", commits.size());
    }
}
