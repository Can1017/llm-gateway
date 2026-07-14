package com.arkgateway.billing.aggregate;

import com.arkgateway.billing.config.BillingProperties;
import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.kafka.BillingOffsetTracker;
import com.arkgateway.billing.service.BillingFlushService;
import org.junit.jupiter.api.Test;

import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.ArgumentMatchers.anyMap;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;

class BillingAggregatorTest {

    @Test
    void restoresSnapshotWhenFlushFails() {
        BillingFlushService flushService = mock(BillingFlushService.class);
        doThrow(new RuntimeException("mysql down"))
                .when(flushService)
                .flushSnapshot(anyMap(), anyList(), anyMap());

        RequestLogBuffer requestLogBuffer = new RequestLogBuffer();
        BillingAggregator aggregator = new BillingAggregator(
                new BillingProperties(),
                flushService,
                new BillingOffsetTracker(),
                requestLogBuffer
        );

        aggregator.accumulate(sampleEvent("evt-1", "trace-1"));
        aggregator.flushAll("test-failure");

        assertEquals(1, aggregator.activeKeyCount());
        assertEquals(1, aggregator.pendingEventCount());
        assertEquals(1, requestLogBuffer.size());
        verify(flushService).flushSnapshot(anyMap(), anyList(), anyMap());
    }

    @Test
    void concurrentFlushDoesNotLoseInFlightAccumulates() throws Exception {
        BillingFlushService flushService = mock(BillingFlushService.class);
        doThrow(new RuntimeException("mysql down"))
                .when(flushService)
                .flushSnapshot(anyMap(), anyList(), anyMap());

        BillingAggregator aggregator = new BillingAggregator(
                new BillingProperties(),
                flushService,
                new BillingOffsetTracker(),
                new RequestLogBuffer()
        );
        int eventCount = 500;
        int flushCount = 100;
        CountDownLatch start = new CountDownLatch(1);
        ExecutorService executor = Executors.newFixedThreadPool(2);

        executor.submit(() -> {
            await(start);
            for (int i = 0; i < eventCount; i++) {
                aggregator.accumulate(sampleEvent("evt-" + i, "trace-" + i));
            }
        });
        executor.submit(() -> {
            await(start);
            for (int i = 0; i < flushCount; i++) {
                aggregator.flushAll("concurrent-test");
            }
        });

        start.countDown();
        executor.shutdown();
        assertTrue(executor.awaitTermination(10, TimeUnit.SECONDS));

        assertEquals(eventCount, aggregator.pendingEventCount());
    }

    private BillingEvent sampleEvent(String eventId, String traceId) {
        return new BillingEvent(
                eventId,
                "req-1",
                traceId,
                1L,
                2L,
                "sk-test...",
                null,
                "TENANT",
                3L,
                "deepseek",
                "text-budget",
                10,
                5,
                15,
                0,
                10,
                0,
                true,
                false,
                200,
                null,
                100L,
                300L,
                0L,
                1_700_000_000_000L
        );
    }

    private void await(CountDownLatch latch) {
        try {
            latch.await();
        } catch (InterruptedException ex) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException(ex);
        }
    }
}
