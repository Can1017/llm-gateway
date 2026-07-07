package com.arkgateway.admin.dto.requestlog;

import java.time.LocalDateTime;

public record RequestLogQuery(
        Long tenantId,
        Long apiKeyId,
        String model,
        Integer status,
        LocalDateTime start,
        LocalDateTime end,
        long page,
        long pageSize
) {
}
