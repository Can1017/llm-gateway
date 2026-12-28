package com.arkgateway.billing.kafka;

import com.arkgateway.billing.aggregate.BillingAggregator;
import com.arkgateway.billing.aggregate.RequestLogBuffer;
import com.arkgateway.billing.config.BillingProperties;
import com.arkgateway.billing.domain.WindowAccumulator;
import com.arkgateway.billing.service.BillingFlushService;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.apache.kafka.clients.consumer.Consumer;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.mockito.Mockito.mock;

class BillingContractTest {

    @Test
    void separatesPendingReconcileFromBillableAndKeepsLegacyCompatible() {
        ObjectMapper mapper = new ObjectMapper();
        RequestLogBuffer logBuffer = new RequestLogBuffer();
        BillingAggregator aggregator = new BillingAggregator(
                new BillingProperties(),
                mock(BillingFlushService.class),
                new BillingOffsetTracker(),
                logBuffer
        );
        BillingEventConsumer consumer = new BillingEventConsumer(mapper, aggregator, new BillingOffsetTracker());
        Consumer<?, ?> kafkaConsumer = mock(Consumer.class);

        // 1. Go Phase 2 normal event without cache breakdown (promptTokens=20, completionTokens=5)
        String normalJson = """
                {"eventId":"evt-norm","requestId":"req-norm","traceId":"tr-1","tenantId":1,"apiKeyId":1,
                 "billingScope":"TENANT","channelId":1,"upstreamProvider":"llama.cpp","modelName":"chat",
                 "promptTokens":20,"completionTokens":5,"totalTokens":25,
                 "promptCacheHitTokens":0,"promptCacheMissTokens":0,"promptCacheWriteTokens":0,
                 "usageStatus":"known","usageReason":"provider_reported","billingState":"ready_for_billing",
                 "committed":true,"responseComplete":true,"streaming":true,"failover":false,"timestamp":1700000000000}
                """;
        // 2. Go Phase 2 usage_then_eof (has token numbers, but responseComplete=false & pending_reconcile)
        String pendingJson = """
                {"eventId":"evt-pend","requestId":"req-pend","traceId":"tr-2","tenantId":1,"apiKeyId":1,
                 "billingScope":"TENANT","channelId":1,"upstreamProvider":"llama.cpp","modelName":"chat",
                 "promptTokens":20,"completionTokens":5,"totalTokens":25,
                 "usageStatus":"unknown","usageReason":"stream_interrupted","billingState":"pending_reconcile",
                 "committed":true,"responseComplete":false,"streaming":true,"failover":false,"timestamp":1700000000000}
                """;
        // 3. Legacy event without Phase 2 fields -> remains billable
        String legacyJson = """
                {"eventId":"evt-leg","requestId":"req-leg","traceId":"tr-3","tenantId":1,"apiKeyId":1,
                 "billingScope":"TENANT","channelId":1,"upstreamProvider":"deepseek","modelName":"chat",
                 "promptTokens":10,"completionTokens":2,"totalTokens":12,
                 "streaming":true,"failover":false,"timestamp":1700000000000}
                """;

        consumer.consume(new ConsumerRecord<>("ark.billing.events", 0, 0L, "k1", normalJson), kafkaConsumer);
        consumer.consume(new ConsumerRecord<>("ark.billing.events", 0, 1L, "k2", pendingJson), kafkaConsumer);
        consumer.consume(new ConsumerRecord<>("ark.billing.events", 0, 2L, "k3", legacyJson), kafkaConsumer);

        // Only normal + legacy enter billable aggregation; all 3 enter request_log.
        assertEquals(2L, aggregator.pendingEventCount());
        assertEquals(3, logBuffer.size());
    }

    @Test
    void inconsistentCacheUsageGoesOnlyToAudit() {
        var logs = new RequestLogBuffer();
        var offsets = new BillingOffsetTracker();
        var aggregator = new BillingAggregator(new BillingProperties(), mock(BillingFlushService.class), offsets, logs);
        var consumer = new BillingEventConsumer(new ObjectMapper(), aggregator, offsets);
        String payload = """
                {"eventId":"bad-split","traceId":"tr-1","requestId":"req-1","tenantId":1,
                 "apiKeyId":1,"channelId":1,"modelName":"chat","billingScope":"TENANT",
                 "promptTokens":20,"completionTokens":5,"totalTokens":25,
                 "promptCacheHitTokens":16,"promptCacheMissTokens":12,
                 "billingState":"ready_for_billing","usageStatus":"known","responseComplete":true}
                """;
        consumer.consume(new ConsumerRecord<>("ark.billing.events", 0, 0L, "k", payload), mock(Consumer.class));
        assertEquals(1, logs.size());
        assertEquals(0, aggregator.pendingEventCount());
    }

    @Test
    void unsplitPromptTokensCountAsCacheMissInAccumulator() {
        WindowAccumulator acc = new WindowAccumulator();
        com.arkgateway.billing.domain.BillingEvent ev = new com.arkgateway.billing.domain.BillingEvent(
                "evt-1", "req-1", "tr-1", 1L, 1L, "sk...", null, "TENANT", 1L,
                "llama.cpp", "chat", 20, 5, 25, 0, 0, 0,
                true, false, 200, null, 10L, 20L, 0L, 1_700_000_000_000L
        );
        acc.accumulate(ev);
        var snap = acc.snapshot();
        assertEquals(20L, snap.promptCacheMissTokens());
        assertEquals(5L, snap.completionTokens());
        assertEquals(25L, snap.totalTokens());
    }
}
