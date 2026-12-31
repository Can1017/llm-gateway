package com.arkgateway.billing.aggregate;

import com.arkgateway.billing.pricing.PriceChangeListener;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

@Component
public class BillingFlushScheduler {

    private final BillingAggregator billingAggregator;

    private final PriceChangeListener priceChanges;

    public BillingFlushScheduler(BillingAggregator billingAggregator, PriceChangeListener priceChanges) {
        this.priceChanges = priceChanges;
        this.billingAggregator = billingAggregator;
    }

    @Scheduled(fixedDelayString = "${ark.billing.aggregate.flush-check-interval-millis:1000}")
    public void checkIdleFlush() {
        if (priceChanges.consumeChange() && billingAggregator.pendingEventCount() > 0) {
            // Reprice pending work promptly, including batches restored after a missing price.
            billingAggregator.flushAll("price-change");
        } else {
            billingAggregator.flushIfStale();
        }
    }
}
