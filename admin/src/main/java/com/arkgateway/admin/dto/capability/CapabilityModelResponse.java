package com.arkgateway.admin.dto.capability;

import java.util.List;

public record CapabilityModelResponse(
        String gatewayModelName,
        Long tenantId,
        String modelType,
        List<CapabilityChannelRouteResponse> routes,
        List<HashRingChannelDistribution> hashRingDistribution
) {
}
