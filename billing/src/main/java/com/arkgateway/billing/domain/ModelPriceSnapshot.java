package com.arkgateway.billing.domain;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

@JsonIgnoreProperties(ignoreUnknown = true)
@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record ModelPriceSnapshot(
        Long id,
        String modelName,
        Long channelId,
        Long promptPricePer1m,
        Long promptPriceCacheHitPer1m,
        Long promptPriceCacheWritePer1m,
        Long completionPricePer1m,
        String currency,
        Integer status
) {
    public boolean enabled() {
        return status == null || status == 1;
    }

    public boolean hasRequiredPrices() {
        return enabled()
                && promptPricePer1m != null && promptPricePer1m >= 0
                && completionPricePer1m != null && completionPricePer1m >= 0;
    }
}
