package com.arkgateway.admin.dto.capability;

public record CapabilityChannelRouteResponse(
        Long mappingId,
        Long channelId,
        String channelName,
        String upstreamModelName,
        Integer weight,
        Integer status
) {
}
