package com.arkgateway.admin.dto.modelprice;

public record ModelPriceQuery(
        String modelName,
        Integer status,
        long pageNo,
        long pageSize
) {
}
