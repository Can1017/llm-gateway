package com.arkgateway.billing.aggregate;

import com.arkgateway.billing.domain.BillingEvent;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicReference;

@Component
public class RequestLogBuffer {

    private final AtomicReference<ConcurrentHashMap<String, BillingEvent>> pendingByTraceId =
            new AtomicReference<>(new ConcurrentHashMap<>());
    private final AtomicLong lastEventMillis = new AtomicLong(System.currentTimeMillis());

    public boolean offer(BillingEvent event) {
        if (event == null || !StringUtils.hasText(event.traceId()) || !StringUtils.hasText(event.eventId())) {
            return false;
        }
        boolean accepted = pendingByTraceId.get().putIfAbsent(event.traceId().trim(), event) == null;
        if (accepted) {
            lastEventMillis.set(System.currentTimeMillis());
        }
        return accepted;
    }

    public int offerAll(List<BillingEvent> events) {
        if (events == null || events.isEmpty()) {
            return 0;
        }
        int accepted = 0;
        for (BillingEvent event : events) {
            if (offer(event)) {
                accepted++;
            }
        }
        return accepted;
    }

    public int size() {
        return pendingByTraceId.get().size();
    }

    public boolean isStale(long maxIdleMillis) {
        if (pendingByTraceId.get().isEmpty()) {
            return false;
        }
        return System.currentTimeMillis() - lastEventMillis.get() >= maxIdleMillis;
    }

    public List<BillingEvent> drain() {
        ConcurrentHashMap<String, BillingEvent> snapshot = pendingByTraceId.getAndSet(new ConcurrentHashMap<>());
        if (snapshot.isEmpty()) {
            return List.of();
        }
        return new ArrayList<>(snapshot.values());
    }
}
