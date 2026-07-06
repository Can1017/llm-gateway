package com.arkgateway.admin.dto.modelmapping;

public record ModelMappingQuery(
        Long tenantId,
        String gatewayModelName,
        String modelType,
        Long channelId,
        Integer status,
        long pageNo,
        long pageSize
) {
}
