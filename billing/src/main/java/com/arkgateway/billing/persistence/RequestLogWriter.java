package com.arkgateway.billing.persistence;

import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.domain.BillingTime;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;

import java.sql.Timestamp;
import java.util.List;

@Component
public class RequestLogWriter {

    private static final Logger log = LoggerFactory.getLogger(RequestLogWriter.class);

    private static final String INSERT_SQL = """
            INSERT IGNORE INTO request_log (
                trace_id, request_id, tenant_id, api_key_id, api_key_prefix,
                model_name, channel_id, upstream_provider, stream, failover,
                prompt_tokens, completion_tokens, total_tokens,
                http_status, error_code, ttfb_ms, duration_ms, created_at
            ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
            """;

    private final JdbcTemplate jdbcTemplate;

    public RequestLogWriter(JdbcTemplate jdbcTemplate) {
        this.jdbcTemplate = jdbcTemplate;
    }

    public void writeBatch(List<BillingEvent> events) {
        if (events == null || events.isEmpty()) {
            return;
        }

        int[][] results = jdbcTemplate.batchUpdate(INSERT_SQL, events, events.size(), (ps, event) -> {
            ps.setString(1, event.traceId());
            ps.setString(2, blankToNull(event.requestId()));
            ps.setLong(3, event.tenantId());
            ps.setLong(4, event.apiKeyId());
            ps.setString(5, blankToNull(event.apiKeyPrefix()));
            ps.setString(6, blankToNull(event.modelName()));
            ps.setLong(7, event.channelId());
            ps.setString(8, blankToNull(event.upstreamProvider()));
            ps.setInt(9, event.streaming() ? 1 : 0);
            ps.setInt(10, event.failover() ? 1 : 0);
            ps.setInt(11, Math.max(0, event.promptTokens()));
            ps.setInt(12, Math.max(0, event.completionTokens()));
            ps.setInt(13, Math.max(0, event.totalTokens()));
            if (event.httpStatus() != null) {
                ps.setInt(14, event.httpStatus());
            } else {
                ps.setNull(14, java.sql.Types.INTEGER);
            }
            ps.setString(15, blankToNull(event.errorCode()));
            if (event.ttfbMs() != null) {
                ps.setInt(16, Math.toIntExact(Math.min(Integer.MAX_VALUE, event.ttfbMs())));
            } else {
                ps.setNull(16, java.sql.Types.INTEGER);
            }
            if (event.durationMs() != null) {
                ps.setInt(17, Math.toIntExact(Math.min(Integer.MAX_VALUE, event.durationMs())));
            } else {
                ps.setNull(17, java.sql.Types.INTEGER);
            }
            ps.setTimestamp(18, Timestamp.valueOf(BillingTime.localDateTimeUtc(event.timestamp())));
        });

        int inserted = 0;
        for (int[] batch : results) {
            for (int row : batch) {
                if (row > 0) {
                    inserted++;
                }
            }
        }
        log.info("request log batch write completed events={} inserted={}", events.size(), inserted);
    }

    private String blankToNull(String value) {
        return StringUtils.hasText(value) ? value.trim() : null;
    }
}
