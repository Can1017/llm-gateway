package com.arkgateway.billing.domain;

public final class BalanceTargetResolver {

    private BalanceTargetResolver() {
    }

    public static BalanceTarget resolve(AggregateKey key, WindowAccumulator.AccumulatorSnapshot snapshot) {
        String scope = snapshot.billingScope();
        if ("USER".equalsIgnoreCase(scope)) {
            long userId = snapshot.balanceUserId() != null ? snapshot.balanceUserId() : 0L;
            if (userId <= 0) {
                throw new IllegalStateException("USER billing scope requires userId for apiKeyId=" + key.apiKeyId());
            }
            return new BalanceTarget("user", userId);
        }
        return new BalanceTarget("tenant", key.tenantId());
    }

    public static BalanceTarget resolve(BillingEvent event) {
        String scope = event.billingScope();
        if ("USER".equalsIgnoreCase(scope)) {
            long userId = event.userId() != null ? event.userId() : 0L;
            if (userId <= 0) {
                throw new IllegalStateException("USER billing scope requires userId for eventId=" + event.eventId());
            }
            return new BalanceTarget("user", userId);
        }
        return new BalanceTarget("tenant", event.tenantId());
    }
}
