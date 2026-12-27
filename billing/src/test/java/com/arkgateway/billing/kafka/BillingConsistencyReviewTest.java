package com.arkgateway.billing.kafka;

import com.arkgateway.billing.aggregate.BillingAggregator;
import com.arkgateway.billing.aggregate.RequestLogBuffer;
import com.arkgateway.billing.config.BillingProperties;
import com.arkgateway.billing.domain.AggregateKey;
import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.domain.WindowAccumulator;
import com.arkgateway.billing.service.BillingFlushService;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.apache.kafka.clients.consumer.Consumer;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.apache.kafka.clients.consumer.OffsetAndMetadata;
import org.apache.kafka.common.TopicPartition;
import org.junit.jupiter.api.Test;

import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.FutureTask;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicLong;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.ArgumentMatchers.anyMap;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;

class BillingConsistencyReviewTest {

    private final ObjectMapper json = new ObjectMapper();
    private final TopicPartition tp = new TopicPartition("review", 0);
    private final Consumer<?, ?> consumer = mock(Consumer.class);
    private final BillingFlushService sink = mock(BillingFlushService.class);
    private final BillingProperties props = new BillingProperties();

    private static String message(String id) {
        return "{\"eventId\":\"" + id + "\",\"requestId\":\"req" + id + "\",\"traceId\":\"tr" + id + "\","
                + "\"modelName\":\"chat\",\"tenantId\":1,\"apiKeyId\":1,\"channelId\":1,\"completionTokens\":5,\"timestamp\":1700000000000}";
    }

    private void send(BillingEventConsumer c, String id, long offset) {
        c.consume(new ConsumerRecord<>("review", 0, offset, id, message(id)), consumer);
    }

    private static void await(CountDownLatch latch) {
        try {
            if (!latch.await(5, TimeUnit.SECONDS)) {
                throw new AssertionError("latch timeout");
            }
        } catch (InterruptedException ex) {
            Thread.currentThread().interrupt();
            throw new AssertionError(ex);
        }
    }

    @Test
    void sealedBatchMustNotCommitNextRecord() throws Exception {
        CountDownLatch enteredFlush = new CountDownLatch(1);
        CountDownLatch bIngested = new CountDownLatch(1);
        BillingOffsetTracker tracker = new BillingOffsetTracker();
        BillingAggregator agg = new BillingAggregator(props, sink, tracker, new RequestLogBuffer());
        BillingEventConsumer listener = new BillingEventConsumer(json, agg, tracker);

        Set<String> flushedFirst = ConcurrentHashMap.newKeySet();
        AtomicLong flushCount = new AtomicLong();
        doAnswer(i -> {
            long n = flushCount.incrementAndGet();
            if (n == 1) {
                Map<AggregateKey, WindowAccumulator> m = i.getArgument(0);
                m.values().forEach(a -> flushedFirst.addAll(a.snapshot().eventIds()));
                enteredFlush.countDown();
                await(bIngested);
            }
            tracker.requestCommit(i.getArgument(2));
            return null;
        }).when(sink).flushSnapshot(anyMap(), anyList(), anyMap());

        AtomicLong committed = new AtomicLong(-1);
        doAnswer(i -> {
            Map<TopicPartition, OffsetAndMetadata> offsets = i.getArgument(0);
            committed.set(offsets.get(tp).offset());
            return null;
        }).when(consumer).commitSync(anyMap());

        send(listener, "A", 0);
        FutureTask<Void> flushA = new FutureTask<>(() -> {
            agg.flushAll("A only");
            return null;
        });
        new Thread(flushA).start();
        await(enteredFlush);
        try {
            send(listener, "B", 1);
        } finally {
            bIngested.countDown();
        }
        flushA.get(6, TimeUnit.SECONDS);

        tracker.tryCommitOnConsumerThread(consumer);
        assertEquals(Set.of("A"), flushedFirst);
        assertEquals(1L, agg.pendingEventCount());
        assertEquals(1L, committed.get(), "flushed=" + flushedFirst + " B pending, next offset=" + committed.get());

        // Flushing B advances commit to 2
        agg.flushAll("B");
        tracker.tryCommitOnConsumerThread(consumer);
        assertEquals(0L, agg.pendingEventCount());
        assertEquals(2L, committed.get());
    }

    @Test
    void capacityFlushIncludesCurrentRecord() {
        props.getAggregate().setMaxPendingEvents(1);
        BillingOffsetTracker tracker = new BillingOffsetTracker();
        BillingAggregator agg = new BillingAggregator(props, sink, tracker, new RequestLogBuffer());
        doAnswer(i -> {
            tracker.requestCommit(i.getArgument(2));
            return null;
        }).when(sink).flushSnapshot(anyMap(), anyList(), anyMap());

        send(new BillingEventConsumer(json, agg, tracker), "A", 0);
        tracker.tryCommitOnConsumerThread(consumer);
        verify(consumer).commitSync(Map.of(tp, new OffsetAndMetadata(1L)));
    }

    @Test
    void failedCommitCanBeRetriedOnIdle() {
        BillingOffsetTracker tracker = new BillingOffsetTracker();
        tracker.requestCommit(Map.of(tp, 1L));
        doThrow(new org.apache.kafka.common.errors.TimeoutException("one failure"))
                .doNothing()
                .when(consumer).commitSync(anyMap());

        assertThrows(org.apache.kafka.common.errors.TimeoutException.class,
                () -> tracker.tryCommitOnConsumerThread(consumer));
        tracker.tryCommitOnConsumerThread(consumer);
        verify(consumer, times(2)).commitSync(anyMap());
    }

    @Test
    void overlapOnFailedFlushDoesNotLeavePhantomCount() throws Exception {
        BillingOffsetTracker tracker = new BillingOffsetTracker();
        BillingAggregator agg = new BillingAggregator(props, sink, tracker, new RequestLogBuffer());
        BillingEvent a = json.readValue(message("A"), BillingEvent.class);
        doAnswer(i -> {
            agg.accumulate(a);
            throw new IllegalStateException("before restore");
        }).doNothing().when(sink).flushSnapshot(anyMap(), anyList(), anyMap());

        agg.accumulate(a);
        agg.flushAll("failure with duplicate in new buffer");
        agg.flushAll("retry");
        assertEquals(0, agg.activeKeyCount());
        assertEquals(0L, agg.pendingEventCount());
    }

    @Test
    void resetAndRestoreRetainDetails() throws Exception {
        WindowAccumulator a = new WindowAccumulator();
        a.accumulate(json.readValue(message("A"), BillingEvent.class));
        WindowAccumulator.AccumulatorSnapshot s = a.snapshotAndReset();
        a.mergeSnapshot(s);
        assertEquals(1, a.snapshot().events().size());
    }

    @Test
    void legacyAndNewStateContract() throws Exception {
        String old = message("A");
        assertTrue(json.readValue(old, BillingEvent.class).isBillable());
        assertFalse(json.readValue(
                old.replace("}", ",\"billingState\":\"rejected\",\"usageStatus\":\"known\",\"responseComplete\":true}"),
                BillingEvent.class
        ).isBillable());
        // Partial v2 message with only usageReason must NOT slip through legacy compatibility.
        assertFalse(json.readValue(
                old.replace("}", ",\"usageReason\":\"stream_interrupted\"}"),
                BillingEvent.class
        ).isBillable());
        // Total-only usage without prompt/completion breakdown must NOT be billed as zero.
        String totalOnly = "{\"eventId\":\"evt-total\",\"requestId\":\"req-total\",\"traceId\":\"tr-total\","
                + "\"modelName\":\"chat\",\"tenantId\":1,\"apiKeyId\":1,\"channelId\":1,"
                + "\"promptTokens\":0,\"completionTokens\":0,\"totalTokens\":25,"
                + "\"billingState\":\"ready_for_billing\",\"usageStatus\":\"known\",\"responseComplete\":true,"
                + "\"usageDetailComplete\":false,\"timestamp\":1700000000000}";
        assertFalse(json.readValue(totalOnly, BillingEvent.class).isBillable());
        // Single omitted pricing field (completionTokens missing) must NOT slip through as billable.
        String partialMissing = "{\"eventId\":\"evt-part\",\"requestId\":\"req-part\",\"traceId\":\"tr-part\","
                + "\"modelName\":\"chat\",\"tenantId\":1,\"apiKeyId\":1,\"channelId\":1,"
                + "\"promptTokens\":20,\"totalTokens\":25,"
                + "\"billingState\":\"ready_for_billing\",\"usageStatus\":\"known\",\"responseComplete\":true,"
                + "\"timestamp\":1700000000000}";
        assertFalse(json.readValue(partialMissing, BillingEvent.class).isBillable());
        // Explicit all-zero breakdown with complete v2 fields stays billable.
        String explicitZero = "{\"eventId\":\"evt-zero\",\"requestId\":\"req-zero\",\"traceId\":\"tr-zero\","
                + "\"modelName\":\"chat\",\"tenantId\":1,\"apiKeyId\":1,\"channelId\":1,"
                + "\"promptTokens\":0,\"completionTokens\":0,\"totalTokens\":0,"
                + "\"billingState\":\"ready_for_billing\",\"usageStatus\":\"known\",\"responseComplete\":true,"
                + "\"usageDetailComplete\":true,\"timestamp\":1700000000000}";
        assertTrue(json.readValue(explicitZero, BillingEvent.class).isBillable());
    }

    @Test
    void missingTraceIdSynthesizesFallbackTraceInRequestLogBuffer() {
        RequestLogBuffer buffer = new RequestLogBuffer();
        BillingEvent missingTrace = new BillingEvent(
                "evt-no-trace", "req-no-trace", null, 310L, 1L, "sk...", null, "TENANT", 1L,
                "mock", "chat", 0, 0, 0, 0, 0, 0, true, false, 200, null, 10L, 20L, 0L,
                1_700_000_000_000L, "unknown", "stream_interrupted", "pending_reconcile", false, false
        );
        assertTrue(buffer.offer(missingTrace));
        assertEquals(1, buffer.size());
    }
}
