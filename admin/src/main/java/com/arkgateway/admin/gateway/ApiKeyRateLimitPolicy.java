package com.arkgateway.admin.gateway;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record ApiKeyRateLimitPolicy(
        Integer rpmLimit,
        Integer tpmLimit,
        Integer dailyReqLimit,
        Integer dailyTokenLimit,
        Integer concurrentLimit,
        Integer status
) {
}
