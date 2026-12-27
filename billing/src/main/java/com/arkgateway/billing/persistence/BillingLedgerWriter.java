package com.arkgateway.billing.persistence;

import com.arkgateway.billing.domain.BatchRow;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;

@Component
public class BillingLedgerWriter {

    private static final String INSERT_SQL = """
            INSERT IGNORE INTO billing_ledger (
                ledger_no, ledger_type, tenant_id, api_key_id, channel_id,
                model_name, date_hour, prompt_tokens, completion_tokens, total_tokens,
                prompt_cache_hit_tokens, prompt_cache_miss_tokens, prompt_cache_write_tokens,
                request_count, cost_units, balance_entity_type, balance_entity_id
            ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
            """;

    private final JdbcTemplate jdbcTemplate;

    public BillingLedgerWriter(JdbcTemplate jdbcTemplate) {
        this.jdbcTemplate = jdbcTemplate;
    }

    @Transactional
    public void writeBatch(List<BatchRow> rows) {
        if (rows == null || rows.isEmpty()) {
            return;
        }
        jdbcTemplate.batchUpdate(INSERT_SQL, rows, rows.size(), (ps, row) -> {
            var key = row.aggregateKey();
            var snapshot = row.snapshot();
            var target = row.balanceTarget();
            ps.setString(1, row.ledgerNo());
            ps.setString(2, "AGGREGATE");
            ps.setLong(3, key.tenantId());
            ps.setLong(4, key.apiKeyId());
            ps.setLong(5, key.channelId());
            ps.setString(6, key.modelName());
            ps.setString(7, key.dateHour());
            ps.setLong(8, snapshot.totalPromptTokens());
            ps.setLong(9, snapshot.completionTokens());
            ps.setLong(10, snapshot.totalTokens());
            ps.setLong(11, snapshot.promptCacheHitTokens());
            ps.setLong(12, snapshot.promptCacheMissTokens());
            ps.setLong(13, snapshot.promptCacheWriteTokens());
            ps.setLong(14, snapshot.requestCount());
            ps.setLong(15, row.costUnits());
            ps.setString(16, target.entityType().equalsIgnoreCase("user") ? "USER" : "TENANT");
            ps.setLong(17, target.entityId());
        });
    }
}
