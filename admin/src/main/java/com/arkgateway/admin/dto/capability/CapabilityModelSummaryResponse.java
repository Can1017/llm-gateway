package com.arkgateway.admin.dto.capability;

public record CapabilityModelSummaryResponse(
        String gatewayModelName,
        Long tenantId,
        int routeCount,
        int totalWeight
) {
}
