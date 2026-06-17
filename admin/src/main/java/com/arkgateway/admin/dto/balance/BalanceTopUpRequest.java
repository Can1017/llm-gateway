package com.arkgateway.admin.dto.balance;

import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Positive;

public record BalanceTopUpRequest(
        @NotNull @Positive Long amountUnits
) {
}
