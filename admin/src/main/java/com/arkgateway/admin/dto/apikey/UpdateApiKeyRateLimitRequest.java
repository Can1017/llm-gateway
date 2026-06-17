package com.arkgateway.admin.dto.apikey;

import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Positive;

public record UpdateApiKeyRateLimitRequest(
        @NotNull @Positive Integer rpmLimit,
        @NotNull @Positive Integer tpmLimit,
        @NotNull Integer dailyReqLimit,
        @NotNull Integer dailyTokenLimit,
        @NotNull @Min(0) Integer concurrentLimit,
        @NotNull Integer status
) {
}
