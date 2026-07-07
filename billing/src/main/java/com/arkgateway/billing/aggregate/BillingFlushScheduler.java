package com.arkgateway.billing.aggregate;

import com.arkgateway.billing.config.BillingProperties;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

@Component
public class BillingFlushScheduler {

    private final BillingAggregator billingAggregator;

    public BillingFlushScheduler(BillingAggregator billingAggregator) {
        this.billingAggregator = billingAggregator;
    }

    @Scheduled(fixedDelayString = "${ark.billing.aggregate.flush-check-interval-millis:1000}")
    public void checkIdleFlush() {
        billingAggregator.flushIfStale();
    }
}
