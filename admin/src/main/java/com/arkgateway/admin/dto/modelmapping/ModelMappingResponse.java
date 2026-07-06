package com.arkgateway.admin.dto.modelmapping;

import java.time.LocalDateTime;

public record ModelMappingResponse(
        Long id,
        Long tenantId,
        String gatewayModelName,
        String modelType,
        Long channelId,
        String upstreamModelName,
        Integer weight,
        Integer canaryPercent,
        Integer status,
        LocalDateTime createdAt,
        LocalDateTime updatedAt
) {
}
