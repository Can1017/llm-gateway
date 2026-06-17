package com.arkgateway.admin.dto.modelmapping;

public record ModelMappingQuery(
        Long tenantId,
        String gatewayModelName,
        Long channelId,
        Integer status,
        long pageNo,
        long pageSize
) {
}
