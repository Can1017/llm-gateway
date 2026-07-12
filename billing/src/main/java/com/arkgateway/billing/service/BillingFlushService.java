package com.arkgateway.billing.service;

import com.arkgateway.billing.domain.AggregateKey;
import com.arkgateway.billing.domain.BatchRow;
import com.arkgateway.billing.domain.BalanceTarget;
import com.arkgateway.billing.domain.BalanceTargetResolver;
import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.domain.ModelPriceSnapshot;
import com.arkgateway.billing.domain.WindowAccumulator;
import com.arkgateway.billing.kafka.BillingOffsetTracker;
import com.arkgateway.billing.persistence.BillingLedgerWriter;
import com.arkgateway.billing.persistence.RequestLogWriter;
import com.arkgateway.billing.pricing.CostCalculator;
import com.arkgateway.billing.pricing.ModelPriceCache;
import com.arkgateway.billing.redis.BatchBalanceDeductor;
import org.apache.kafka.common.TopicPartition;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;

@Service
public class BillingFlushService {

    private static final Logger log = LoggerFactory.getLogger(BillingFlushService.class);

    private final ModelPriceCache modelPriceCache;
    private final CostCalculator costCalculator;
    private final BatchBalanceDeductor batchBalanceDeductor;
    private final BillingLedgerWriter billingLedgerWriter;
    private final RequestLogWriter requestLogWriter;
    private final BillingOffsetTracker billingOffsetTracker;

    public BillingFlushService(
            ModelPriceCache modelPriceCache,
            CostCalculator costCalculator,
            BatchBalanceDeductor batchBalanceDeductor,
            BillingLedgerWriter billingLedgerWriter,
            RequestLogWriter requestLogWriter,
            BillingOffsetTracker billingOffsetTracker
    ) {
        this.modelPriceCache = modelPriceCache;
        this.costCalculator = costCalculator;
        this.batchBalanceDeductor = batchBalanceDeductor;
        this.billingLedgerWriter = billingLedgerWriter;
        this.requestLogWriter = requestLogWriter;
        this.billingOffsetTracker = billingOffsetTracker;
    }

    public void flushSnapshot(
            Map<AggregateKey, WindowAccumulator> snapshot,
            List<BillingEvent> requestLogEvents,
            Map<TopicPartition, Long> offsetsSnapshot
    ) {
        writeRequestLogs(requestLogEvents);
        List<BatchRow> batch = new ArrayList<>(snapshot.size());
        for (Map.Entry<AggregateKey, WindowAccumulator> entry : snapshot.entrySet()) {
            AggregateKey key = entry.getKey();
            WindowAccumulator.AccumulatorSnapshot accSnapshot = entry.getValue().snapshot();
            if (accSnapshot.requestCount() <= 0) {
                continue;
            }

            ModelPriceSnapshot price;
            try {
                price = modelPriceCache.get(key.modelName(), key.channelId());
                if (price == null) {
                    log.error("skip flush row because model price cache miss model={} channelId={}", key.modelName(), key.channelId());
                    continue;
                }
                BalanceTarget balanceTarget = BalanceTargetResolver.resolve(key, accSnapshot);
                long costUnits = costCalculator.computeCost(key.modelName(), key.channelId(), price, accSnapshot);
                batch.add(new BatchRow(
                        key,
                        accSnapshot,
                        balanceTarget,
                        costUnits,
                        buildLedgerNo(key, accSnapshot)
                ));
            } catch (Exception ex) {
                log.error("failed to build billing batch row key={}", key, ex);
            }
        }

        if (batch.isEmpty()) {
            billingOffsetTracker.requestCommit(offsetsSnapshot);
            return;
        }

        List<BatchBalanceDeductor.DeductResult> deductResults = batchBalanceDeductor.deductBatch(batch);
        Set<String> succeededLedgerNos = new HashSet<>();
        for (BatchBalanceDeductor.DeductResult result : deductResults) {
            if (result.applied()) {
                succeededLedgerNos.add(result.ledgerNo());
            }
        }

        List<BatchRow> succeededRows = batch.stream()
                .filter(row -> succeededLedgerNos.contains(row.ledgerNo()))
                .toList();
        if (!succeededRows.isEmpty()) {
            billingLedgerWriter.writeBatch(succeededRows);
            log.info("billing flush completed rows={} costUnits={}",
                    succeededRows.size(),
                    succeededRows.stream().mapToLong(BatchRow::costUnits).sum());
        }

        billingOffsetTracker.requestCommit(offsetsSnapshot);
    }

    private void writeRequestLogs(List<BillingEvent> requestLogEvents) {
        if (requestLogEvents == null || requestLogEvents.isEmpty()) {
            return;
        }
        try {
            requestLogWriter.writeBatch(requestLogEvents);
        } catch (Exception ex) {
            log.error("request log batch write failed events={}", requestLogEvents.size(), ex);
        }
    }

    static String buildLedgerNo(AggregateKey key, WindowAccumulator.AccumulatorSnapshot snapshot) {
        String source = String.join("|",
                String.valueOf(key.tenantId()),
                String.valueOf(key.apiKeyId()),
                nullToEmpty(key.modelName()),
                String.valueOf(key.channelId()),
                nullToEmpty(key.dateHour()),
                String.join(",", new TreeSet<>(snapshot.eventIds()))
        );

        try {
            byte[] digest = MessageDigest.getInstance("SHA-256")
                    .digest(source.getBytes(StandardCharsets.UTF_8));
            return "AGG-" + HexFormat.of().formatHex(digest).substring(0, 60);
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("SHA-256 algorithm is unavailable", ex);
        }
    }

    private static String nullToEmpty(String value) {
        return value == null ? "" : value;
    }
}
