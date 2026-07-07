package com.arkgateway.billing.persistence;

import org.springframework.data.jpa.repository.JpaRepository;

public interface BillingLedgerRepository extends JpaRepository<BillingLedger, Long> {
}
