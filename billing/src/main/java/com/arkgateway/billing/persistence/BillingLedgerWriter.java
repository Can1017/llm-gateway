package com.arkgateway.billing.persistence;

import com.arkgateway.billing.domain.BatchRow;
import org.springframework.stereotype.Component;
import org.springframework.transaction.annotation.Transactional;

import java.util.ArrayList;
import java.util.List;

@Component
public class BillingLedgerWriter {

    private final BillingLedgerRepository billingLedgerRepository;

    public BillingLedgerWriter(BillingLedgerRepository billingLedgerRepository) {
        this.billingLedgerRepository = billingLedgerRepository;
    }

    @Transactional
    public void writeBatch(List<BatchRow> rows) {
        if (rows == null || rows.isEmpty()) {
            return;
        }
        List<BillingLedger> entities = new ArrayList<>(rows.size());
        for (BatchRow row : rows) {
            entities.add(toEntity(row));
        }
        billingLedgerRepository.saveAll(entities);
    }

    private BillingLedger toEntity(BatchRow row) {
        var key = row.aggregateKey();
        var snapshot = row.snapshot();
        var target = row.balanceTarget();

        BillingLedger ledger = new BillingLedger();
        ledger.setLedgerNo(row.ledgerNo());
        ledger.setLedgerType("AGGREGATE");
        ledger.setTenantId(key.tenantId());
        ledger.setApiKeyId(key.apiKeyId());
        ledger.setChannelId(key.channelId());
        ledger.setModelName(key.modelName());
        ledger.setDateHour(key.dateHour());
        ledger.setPromptTokens(snapshot.totalPromptTokens());
        ledger.setCompletionTokens(snapshot.completionTokens());
        ledger.setTotalTokens(snapshot.totalTokens());
        ledger.setPromptCacheHitTokens(snapshot.promptCacheHitTokens());
        ledger.setPromptCacheMissTokens(snapshot.promptCacheMissTokens());
        ledger.setPromptCacheWriteTokens(snapshot.promptCacheWriteTokens());
        ledger.setRequestCount(snapshot.requestCount());
        ledger.setCostUnits(row.costUnits());
        ledger.setBalanceEntityType(target.entityType().equalsIgnoreCase("user") ? "USER" : "TENANT");
        ledger.setBalanceEntityId(target.entityId());
        return ledger;
    }
}
