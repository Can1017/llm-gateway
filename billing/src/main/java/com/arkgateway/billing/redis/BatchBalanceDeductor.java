package com.arkgateway.billing.redis;

import com.arkgateway.billing.domain.BalanceTarget;
import com.arkgateway.billing.domain.BatchRow;
import com.arkgateway.billing.domain.BillingEvent;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.script.DefaultRedisScript;
import org.springframework.stereotype.Component;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

@Component
public class BatchBalanceDeductor {

    private final StringRedisTemplate stringRedisTemplate;
    private final DefaultRedisScript<List> deductScript;

    public BatchBalanceDeductor(
            StringRedisTemplate stringRedisTemplate,
            DefaultRedisScript<List> batchDeductScript
    ) {
        this.stringRedisTemplate = stringRedisTemplate;
        this.deductScript = batchDeductScript;
    }

    public List<DeductResult> deductEvents(List<EventCharge> charges) {
        if (charges == null || charges.isEmpty()) {
            return List.of();
        }

        List<String> args = new ArrayList<>(charges.size() * 4);
        for (EventCharge charge : charges) {
            args.add(charge.balanceTarget().entityType());
            args.add(String.valueOf(charge.balanceTarget().entityId()));
            args.add(String.valueOf(charge.costUnits()));
            args.add(charge.event().eventId());
        }

        @SuppressWarnings("unchecked")
        List<?> raw = stringRedisTemplate.execute(
                deductScript,
                Collections.singletonList("billing:batch:deduct"),
                args.toArray(new String[0])
        );
        if (raw == null || raw.size() != charges.size() * 2) {
            throw new IllegalStateException(
                    "incomplete redis deduct response expected=" + (charges.size() * 2)
                            + " actual=" + (raw == null ? "null" : raw.size())
            );
        }

        List<DeductResult> results = new ArrayList<>(charges.size());
        for (int i = 0; i < charges.size(); i++) {
            int base = i * 2;
            int status = requireStatus(raw.get(base));
            long balanceAfter = requireLong(raw.get(base + 1));
            results.add(new DeductResult(
                    charges.get(i).event().eventId(),
                    status,
                    balanceAfter
            ));
        }
        return results;
    }

    public String getDeductProof(String eventId) {
        if (eventId == null || eventId.isBlank()) {
            return null;
        }
        return stringRedisTemplate.opsForValue().get("balance:evt:" + eventId);
    }

    public List<DeductResult> deductBatch(List<BatchRow> rows) {
        if (rows == null || rows.isEmpty()) {
            return List.of();
        }
        List<String> args = new ArrayList<>(rows.size() * 4);
        for (BatchRow row : rows) {
            args.add(row.balanceTarget().entityType());
            args.add(String.valueOf(row.balanceTarget().entityId()));
            args.add(String.valueOf(row.costUnits()));
            args.add(row.ledgerNo());
        }
        @SuppressWarnings("unchecked")
        List<?> raw = stringRedisTemplate.execute(
                deductScript,
                Collections.singletonList("billing:batch:deduct"),
                args.toArray(new String[0])
        );
        if (raw == null || raw.size() != rows.size() * 2) {
            throw new IllegalStateException(
                    "incomplete redis deduct response expected=" + (rows.size() * 2)
                            + " actual=" + (raw == null ? "null" : raw.size())
            );
        }
        List<DeductResult> results = new ArrayList<>(rows.size());
        for (int i = 0; i < rows.size(); i++) {
            int base = i * 2;
            int status = requireStatus(raw.get(base));
            long balanceAfter = requireLong(raw.get(base + 1));
            results.add(new DeductResult(
                    rows.get(i).ledgerNo(),
                    status,
                    balanceAfter
            ));
        }
        return results;
    }

    private long requireLong(Object value) {
        if (value instanceof Number number) {
            return number.longValue();
        }
        if (value instanceof String decimal) {
            try {
                return Long.parseLong(decimal);
            } catch (NumberFormatException ex) {
                throw new IllegalStateException("invalid integer in Redis debit reply", ex);
            }
        }
        throw new IllegalStateException("unexpected non-numeric redis deduct response value=" + value);
    }

    private int requireStatus(Object value) {
        long status = requireLong(value);
        if (status != -1L && status != 0L && status != 1L) {
            throw new IllegalStateException("unexpected redis deduct status=" + status);
        }
        return (int) status;
    }

    public record EventCharge(BillingEvent event, BalanceTarget balanceTarget, long costUnits) {
        public String expectedProof() {
            return balanceTarget.entityType() + ":" + balanceTarget.entityId() + ":" + costUnits;
        }
    }

    public record DeductResult(String idempotencyKey, int status, long balanceAfter) {
        public boolean applied() {
            return status == 1;
        }

        public boolean verified() {
            return status == 0 || status == 1;
        }
    }
}
