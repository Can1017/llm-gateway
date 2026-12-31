package com.arkgateway.billing.pricing;

import com.fasterxml.jackson.databind.ObjectMapper;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.data.redis.connection.Message;
import org.springframework.data.redis.connection.MessageListener;
import org.springframework.data.redis.connection.SubscriptionListener;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.util.concurrent.atomic.AtomicBoolean;

/**
 * Coalesce notifications without running database work on a Redis callback.
 * Prices always come from Redis snapshots, never from message order or payload.
 */
@Component
public class PriceChangeListener implements MessageListener, SubscriptionListener {
    private static final Logger log = LoggerFactory.getLogger(PriceChangeListener.class);
    private final ObjectMapper mapper;
    private final AtomicBoolean changed = new AtomicBoolean();

    public PriceChangeListener(ObjectMapper mapper) {
        this.mapper = mapper;
    }

    @Override
    public void onMessage(Message message, byte[] pattern) {
        try {
            if ("MODEL_PRICE_UPDATED".equals(mapper.readTree(message.getBody()).path("event_type").asText())) {
                changed.set(true);
            }
        } catch (IOException e) {
            log.warn("Ignoring malformed gateway configuration notification");
        }
    }

    @Override
    public void onChannelSubscribed(byte[] channel, long count) {
        // A resubscription may have missed a price update.
        changed.set(true);
    }

    public boolean consumeChange() {
        return changed.getAndSet(false);
    }
}
