package com.arkgateway.billing.pricing;

import com.arkgateway.billing.domain.BillingEvent;
import com.arkgateway.billing.domain.ModelPriceSnapshot;
import com.arkgateway.billing.domain.WindowAccumulator;
import org.springframework.stereotype.Component;

import java.math.BigInteger;

@Component
public class CostCalculator {

    public long computeCost(String modelName, long channelId, ModelPriceSnapshot price, WindowAccumulator.AccumulatorSnapshot snapshot) {
        if (price == null || !price.enabled()) {
            throw new IllegalStateException("model price unavailable for model=" + modelName + " channelId=" + channelId);
        }

        long cost = 0;
        cost = Math.addExact(cost, scaledCost(snapshot.promptCacheHitTokens(), price.promptPriceCacheHitPer1m()));
        cost = Math.addExact(cost, scaledCost(snapshot.promptCacheMissTokens(), price.promptPricePer1m()));
        cost = Math.addExact(cost, scaledCost(snapshot.promptCacheWriteTokens(), price.promptPriceCacheWritePer1m()));
        cost = Math.addExact(cost, scaledCost(snapshot.completionTokens(), price.completionPricePer1m()));
        return cost;
    }

    public long computeEventCost(String modelName, long channelId, ModelPriceSnapshot price, BillingEvent event) {
        if (!event.isBillable()) {
            throw new IllegalArgumentException("cannot price a non-billable event");
        }
        if (price == null || !price.hasRequiredPrices()) {
            throw new IllegalStateException("model price unavailable or incomplete for model=" + modelName + " channelId=" + channelId);
        }
        if (event.promptCacheHitTokens() > 0
                && (price.promptPriceCacheHitPer1m() == null || price.promptPriceCacheHitPer1m() < 0)) {
            throw new IllegalStateException("cache-hit price missing for model=" + modelName + " channelId=" + channelId);
        }
        if (event.promptCacheWriteTokens() > 0
                && (price.promptPriceCacheWritePer1m() == null || price.promptPriceCacheWritePer1m() < 0)) {
            throw new IllegalStateException("cache-write price missing for model=" + modelName + " channelId=" + channelId);
        }
        long cost = 0;
        cost = Math.addExact(cost, scaledCost(Math.max(0, event.promptCacheHitTokens()), price.promptPriceCacheHitPer1m()));
        cost = Math.addExact(cost, scaledCost(event.effectivePromptCacheMissTokens(), price.promptPricePer1m()));
        cost = Math.addExact(cost, scaledCost(Math.max(0, event.promptCacheWriteTokens()), price.promptPriceCacheWritePer1m()));
        cost = Math.addExact(cost, scaledCost(event.safeCompletionTokens(), price.completionPricePer1m()));
        return cost;
    }

    private long scaledCost(long tokens, Long pricePer1m) {
        if (tokens <= 0 || pricePer1m == null || pricePer1m <= 0) {
            return 0;
        }
        if (tokens <= Long.MAX_VALUE / pricePer1m) {
            return tokens * pricePer1m / 1_000_000L;
        }
        // Preserve per-tier truncation even when only the intermediate product overflows.
        return BigInteger.valueOf(tokens).multiply(BigInteger.valueOf(pricePer1m))
                .divide(BigInteger.valueOf(1_000_000L)).longValueExact();
    }
}
