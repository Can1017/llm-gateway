package com.arkgateway.admin.dto.modelprice;

public record ModelPriceQuery(
        String modelName,
        Long channelId,
        Integer status,
        long pageNo,
        long pageSize
) {
}
