package com.arkgateway.billing.aggregate;

import com.arkgateway.billing.domain.BillingEvent;
import org.junit.jupiter.api.Test;

import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

class RequestLogBufferTest {

    @Test
    void deduplicatesByTraceIdAndDrainsSnapshot() {
        RequestLogBuffer buffer = new RequestLogBuffer();
        BillingEvent first = sampleEvent("evt-1", "trace-1");
        BillingEvent duplicateTrace = sampleEvent("evt-2", "trace-1");

        assertTrue(buffer.offer(first));
        assertFalse(buffer.offer(duplicateTrace));
        assertEquals(1, buffer.size());

        var drained = buffer.drain();
        assertEquals(1, drained.size());
        assertEquals("trace-1", drained.get(0).traceId());
        assertEquals(0, buffer.size());
    }

    @Test
    void offersDrainedEventsBackInBatch() {
        RequestLogBuffer buffer = new RequestLogBuffer();
        BillingEvent first = sampleEvent("evt-1", "trace-1");
        BillingEvent second = sampleEvent("evt-2", "trace-2");

        assertEquals(2, buffer.offerAll(List.of(first, second)));
        assertEquals(2, buffer.size());
        assertEquals(0, buffer.offerAll(List.of(first)));
        assertEquals(2, buffer.size());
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
}
