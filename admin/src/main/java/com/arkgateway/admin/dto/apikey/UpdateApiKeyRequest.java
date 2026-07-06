package com.arkgateway.admin.dto.apikey;

import com.arkgateway.admin.enums.ModelAccessTier;
import jakarta.validation.constraints.NotNull;

public record UpdateApiKeyRequest(
        @NotNull ModelAccessTier modelAccessTier
) {
}
