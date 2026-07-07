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
import java.util.concurrent.atomic.AtomicReference;

/**
 * Tracks consumed offsets and commits them only on the Kafka listener thread.
 * KafkaConsumer is not thread-safe; flush/scheduler threads must never call commitSync.
 */
@Component
public class BillingOffsetTracker {

    private static final Logger log = LoggerFactory.getLogger(BillingOffsetTracker.class);

    private final ConcurrentHashMap<TopicPartition, Long> pendingOffsets = new ConcurrentHashMap<>();
    private final AtomicReference<Map<TopicPartition, Long>> requestedCommit = new AtomicReference<>();

    public void record(ConsumerRecord<?, ?> record) {
        TopicPartition partition = new TopicPartition(record.topic(), record.partition());
        pendingOffsets.merge(partition, record.offset() + 1, Math::max);
    }

    public Map<TopicPartition, Long> snapshotPending() {
        return Map.copyOf(pendingOffsets);
    }

    /**
     * Called from flush/shutdown threads after a successful billing flush.
     */
    public void requestCommit(Map<TopicPartition, Long> offsets) {
        if (offsets == null || offsets.isEmpty()) {
            return;
        }
        requestedCommit.set(Map.copyOf(offsets));
        log.debug("requested kafka offset commit partitions={}", offsets.size());
    }

    /**
     * Must run on the Kafka listener thread only.
     */
    public void tryCommitOnConsumerThread(Consumer<?, ?> consumer) {
        Map<TopicPartition, Long> toCommit = requestedCommit.getAndSet(null);
        if (toCommit == null || toCommit.isEmpty()) {
            return;
        }

        Map<TopicPartition, OffsetAndMetadata> commits = new HashMap<>();
        toCommit.forEach((partition, offset) -> commits.put(partition, new OffsetAndMetadata(offset)));
        consumer.commitSync(commits);
        log.info("committed kafka offsets partitions={}", commits.size());
    }
}
