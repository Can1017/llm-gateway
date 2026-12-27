package com.arkgateway.billing.persistence;

import com.arkgateway.billing.domain.BatchRow;
import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.redis.BatchBalanceDeductor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Function;

/**
 * Persists request_log audit records, billing_event authoritative rows (PENDING_DEDUCT),
 * conflict annotations, and billing_ledger rows inside one MySQL transaction before Redis runs.
 */
@Service
public class BillingMySqlCommitter {

    private final RequestLogWriter requestLogWriter;
    private final BillingEventArchiveWriter billingEventArchiveWriter;
    private final BillingLedgerWriter billingLedgerWriter;

    public BillingMySqlCommitter(
            RequestLogWriter requestLogWriter,
            BillingEventArchiveWriter billingEventArchiveWriter,
            BillingLedgerWriter billingLedgerWriter
    ) {
        this.requestLogWriter = requestLogWriter;
        this.billingEventArchiveWriter = billingEventArchiveWriter;
        this.billingLedgerWriter = billingLedgerWriter;
    }

    public Map<String, BillingEventArchiveWriter.ExistingEventRow> findExisting(List<BillingEvent> events) {
        return billingEventArchiveWriter.findExistingByEventOrRequest(events);
    }

    @Transactional
    public BillingEventArchiveWriter.ArchiveOutcome commit(
            List<BillingEvent> requestLogEvents,
            List<BatchBalanceDeductor.EventCharge> charges,
            Function<Set<BatchBalanceDeductor.EventCharge>, List<BatchRow>> rowBuilder
    ) {
        if (requestLogEvents != null && !requestLogEvents.isEmpty()) {
            requestLogWriter.writeBatch(requestLogEvents);
        }
        if (charges == null || charges.isEmpty()) {
            return BillingEventArchiveWriter.ArchiveOutcome.empty();
        }
        BillingEventArchiveWriter.ArchiveOutcome outcome = billingEventArchiveWriter.insertOrLoad(charges);
        for (BillingEvent conflict : outcome.conflictEvents()) {
            requestLogWriter.markConflictErrorCode(
                    RequestLogWriter.resolveTraceId(conflict),
                    "billing_identity_conflict"
            );
        }
        if (!outcome.newlyInsertedCharges().isEmpty()) {
            List<BatchRow> ledgerRows = rowBuilder.apply(outcome.newlyInsertedCharges());
            if (!ledgerRows.isEmpty()) {
                billingLedgerWriter.writeBatch(ledgerRows);
            }
        }
        return outcome;
    }

    public void markEventsDeducting(List<String> eventIds) {
        billingEventArchiveWriter.markDeducting(eventIds);
    }

    public void markEventsConsumed(List<String> eventIds) {
        billingEventArchiveWriter.markConsumed(eventIds);
    }

    public void markEventsReconcileRequired(Map<String, String> eventErrors) {
        billingEventArchiveWriter.markReconcileRequired(eventErrors);
    }
}
