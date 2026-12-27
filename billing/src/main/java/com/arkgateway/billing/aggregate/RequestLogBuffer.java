package com.arkgateway.billing.aggregate;

import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.persistence.RequestLogWriter;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicReference;

@Component
public class RequestLogBuffer {

    private final AtomicReference<LogBuffer> activeBuffer = new AtomicReference<>(new LogBuffer());
    private final AtomicLong lastEventMillis = new AtomicLong(System.currentTimeMillis());

    public boolean offer(BillingEvent event) {
        String traceKey = RequestLogWriter.resolveTraceId(event);
        if (event == null || !StringUtils.hasText(traceKey) || !StringUtils.hasText(event.eventId())) {
            return false;
        }
        boolean accepted;
        while (true) {
            LogBuffer buffer = activeBuffer.get();
            if (!buffer.tryEnter()) {
                Thread.onSpinWait();
                continue;
            }
            try {
                if (activeBuffer.get() != buffer) {
                    continue;
                }
                accepted = buffer.pendingByTraceId.putIfAbsent(traceKey, event) == null;
                break;
            } finally {
                buffer.exit();
            }
        }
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
        return activeBuffer.get().pendingByTraceId.size();
    }

    public boolean isStale(long maxIdleMillis) {
        if (activeBuffer.get().pendingByTraceId.isEmpty()) {
            return false;
        }
        return System.currentTimeMillis() - lastEventMillis.get() >= maxIdleMillis;
    }

    public List<BillingEvent> drain() {
        ConcurrentHashMap<String, BillingEvent> snapshot = sealAndSwapActiveBuffer().pendingByTraceId;
        if (snapshot.isEmpty()) {
            return List.of();
        }
        return new ArrayList<>(snapshot.values());
    }

    private LogBuffer sealAndSwapActiveBuffer() {
        while (true) {
            LogBuffer current = activeBuffer.get();
            if (!current.seal()) {
                Thread.onSpinWait();
                continue;
            }

            LogBuffer next = new LogBuffer();
            if (activeBuffer.compareAndSet(current, next)) {
                current.awaitNoWriters();
                return current;
            }

            current.unseal();
        }
    }

    private static final class LogBuffer {
        private final ConcurrentHashMap<String, BillingEvent> pendingByTraceId = new ConcurrentHashMap<>();
        private final AtomicBoolean sealed = new AtomicBoolean();
        private final AtomicInteger inFlightWriters = new AtomicInteger();

        private boolean tryEnter() {
            if (sealed.get()) {
                return false;
            }
            inFlightWriters.incrementAndGet();
            if (sealed.get()) {
                inFlightWriters.decrementAndGet();
                return false;
            }
            return true;
        }

        private void exit() {
            inFlightWriters.decrementAndGet();
        }

        private boolean seal() {
            return sealed.compareAndSet(false, true);
        }

        private void unseal() {
            sealed.set(false);
        }

        private void awaitNoWriters() {
            while (inFlightWriters.get() > 0) {
                Thread.onSpinWait();
            }
        }
    }
}
