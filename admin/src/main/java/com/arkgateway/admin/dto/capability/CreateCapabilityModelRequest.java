package com.arkgateway.admin.dto.capability;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotEmpty;
import jakarta.validation.constraints.Size;

import java.util.List;

public record CreateCapabilityModelRequest(
        Long tenantId,
        @NotBlank String gatewayModelName,
        @NotEmpty @Size(min = 2) @Valid List<CapabilityChannelRouteRequest> routes
) {
}
