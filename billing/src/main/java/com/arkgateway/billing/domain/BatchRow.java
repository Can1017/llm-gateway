package com.arkgateway.billing.domain;

public record BatchRow(
        AggregateKey aggregateKey,
        WindowAccumulator.AccumulatorSnapshot snapshot,
        BalanceTarget balanceTarget,
        long costUnits,
        String ledgerNo
) {
}
