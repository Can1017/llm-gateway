package com.arkgateway.billing.domain;

public record AggregateKey(
        long tenantId,
        long apiKeyId,
        String modelName,
        long channelId,
        String dateHour
) {
}
