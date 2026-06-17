package com.arkgateway.admin.dto.channel;

public record ChannelQuery(
        String provider,
        Integer status,
        Integer priority,
        long pageNo,
        long pageSize
) {
}
