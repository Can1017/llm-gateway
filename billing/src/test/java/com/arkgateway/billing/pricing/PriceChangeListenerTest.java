package com.arkgateway.billing.pricing;

import com.arkgateway.billing.aggregate.BillingAggregator;
import com.arkgateway.billing.aggregate.BillingFlushScheduler;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;
import org.springframework.data.redis.connection.DefaultMessage;

import static java.nio.charset.StandardCharsets.UTF_8;
import static org.mockito.Mockito.*;

class PriceChangeListenerTest {
    @Test
    void onlyPriceChangesAndSubscriptionRecoveryWakePendingWork() {
        BillingAggregator billing = mock(BillingAggregator.class);
        when(billing.pendingEventCount()).thenReturn(3L);
        PriceChangeListener listener = new PriceChangeListener(new ObjectMapper());
        BillingFlushScheduler scheduler = new BillingFlushScheduler(billing, listener);
        byte[] topic = "gateway-config-sync".getBytes(UTF_8);
        listener.onMessage(new DefaultMessage(topic, "{\"event_type\":\"CHANNEL_UPDATED\"}".getBytes(UTF_8)), null);
        scheduler.checkIdleFlush();
        verify(billing, never()).flushAll(anyString());

        var update = new DefaultMessage(topic, "{\"event_type\":\"MODEL_PRICE_UPDATED\"}".getBytes(UTF_8));
        listener.onMessage(update, null);
        listener.onMessage(update, null);
        scheduler.checkIdleFlush();
        scheduler.checkIdleFlush();
        verify(billing).flushAll("price-change");
        listener.onChannelSubscribed(topic, 1);
        scheduler.checkIdleFlush();
        verify(billing, times(2)).flushAll("price-change");
    }
}
