package com.arkgateway.billing;

import com.arkgateway.billing.aggregate.BillingAggregator;
import jakarta.annotation.PreDestroy;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

import java.util.concurrent.TimeUnit;

@Component
public class BillingShutdownHook {

    private static final Logger log = LoggerFactory.getLogger(BillingShutdownHook.class);

    private final BillingAggregator billingAggregator;

    public BillingShutdownHook(BillingAggregator billingAggregator) {
        this.billingAggregator = billingAggregator;
    }

    @PreDestroy
    public void shutdown() {
        log.info("billing engine shutting down, flushing remaining aggregates");
        billingAggregator.flushAll("shutdown");
        try {
            TimeUnit.SECONDS.sleep(1);
        } catch (InterruptedException ex) {
            Thread.currentThread().interrupt();
        }
    }
}
