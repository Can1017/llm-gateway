package com.arkgateway.admin.dto.apikey;

import com.arkgateway.admin.enums.ModelAccessTier;

public record ApiKeyQuery(
        Long tenantId,
        ModelAccessTier modelAccessTier,
        long pageNo,
        long pageSize
) {
}
