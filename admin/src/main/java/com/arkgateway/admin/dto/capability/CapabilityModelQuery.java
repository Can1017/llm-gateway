package com.arkgateway.admin.dto.capability;

public record CapabilityModelQuery(
        Long tenantId,
        String gatewayModelName,
        long pageNo,
        long pageSize
) {
}
