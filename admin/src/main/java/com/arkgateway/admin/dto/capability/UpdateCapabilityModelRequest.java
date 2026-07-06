package com.arkgateway.admin.dto.capability;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotEmpty;
import jakarta.validation.constraints.Size;

import java.util.List;

public record UpdateCapabilityModelRequest(
        @NotEmpty @Size(min = 2) @Valid List<CapabilityChannelRouteRequest> routes
) {
}
