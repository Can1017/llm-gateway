package com.arkgateway.billing.kafka;

import org.apache.kafka.clients.consumer.Consumer;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.apache.kafka.common.TopicPartition;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.Map;

import static org.mockito.ArgumentMatchers.anyMap;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

@ExtendWith(MockitoExtension.class)
class BillingOffsetTrackerTest {

    @Mock
    private Consumer<?, ?> consumer;

    private final BillingOffsetTracker tracker = new BillingOffsetTracker();

    @Test
    void commitsOnlyOnConsumerThread() {
        ConsumerRecord<String, String> record = new ConsumerRecord<>("ark.billing.events", 0, 10L, "k", "{}");
        tracker.record(record);

        Map<TopicPartition, Long> snapshot = tracker.snapshotPending();
        tracker.requestCommit(snapshot);

        tracker.tryCommitOnConsumerThread(consumer);
        verify(consumer).commitSync(anyMap());
    }

    @Test
    void skipsCommitWhenNotRequested() {
        tracker.tryCommitOnConsumerThread(consumer);
        verify(consumer, never()).commitSync(anyMap());
    }
}
