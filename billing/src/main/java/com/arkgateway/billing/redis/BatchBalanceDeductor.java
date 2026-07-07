package com.arkgateway.billing.redis;

import com.arkgateway.billing.domain.BatchRow;
import org.springframework.core.io.ClassPathResource;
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

    public BatchBalanceDeductor(StringRedisTemplate stringRedisTemplate) {
        this.stringRedisTemplate = stringRedisTemplate;
        this.deductScript = new DefaultRedisScript<>();
        this.deductScript.setLocation(new ClassPathResource("redis/batch_deduct.lua"));
        this.deductScript.setResultType(List.class);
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
        List<Long> raw = stringRedisTemplate.execute(
                deductScript,
                Collections.singletonList("billing:batch:deduct"),
                args.toArray(new String[0])
        );
        if (raw == null || raw.isEmpty()) {
            return List.of();
        }

        List<DeductResult> results = new ArrayList<>(rows.size());
        for (int i = 0; i < rows.size(); i++) {
            int base = i * 2;
            if (base + 1 >= raw.size()) {
                break;
            }
            results.add(new DeductResult(
                    rows.get(i).ledgerNo(),
                    toLong(raw.get(base)) == 1L,
                    toLong(raw.get(base + 1))
            ));
        }
        return results;
    }

    private long toLong(Object value) {
        if (value instanceof Number number) {
            return number.longValue();
        }
        return 0L;
    }

    public record DeductResult(String ledgerNo, boolean applied, long balanceAfter) {
    }
}
