package com.arkgateway.admin.dto.capability;

public record HashRingChannelDistribution(
        Long channelId,
        String channelName,
        Integer weight,
        Integer vnodeCount,
        Double ringSharePercent
) {
}
