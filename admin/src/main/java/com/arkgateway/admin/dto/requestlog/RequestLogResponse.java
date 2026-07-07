package com.arkgateway.admin.dto.requestlog;

import java.time.LocalDateTime;

public record RequestLogResponse(
        String traceId,
        Long apiKeyId,
        String apiKeyPrefix,
        String modelName,
        Long channelId,
        String channelName,
        String provider,
        boolean streaming,
        boolean failover,
        RequestLogTokens tokens,
        Integer httpStatus,
        String errorCode,
        Integer ttfbMs,
        Integer durationMs,
        LocalDateTime createdAt
) {
    public record RequestLogTokens(int prompt, int completion, int total) {
    }
}
