package com.arkgateway.admin.util;

import java.math.BigDecimal;
import java.math.RoundingMode;

public final class CostUnitsConverter {

    /** 1 CNY = 100,000 micro-units (see billing_ledger.cost_units). */
    public static final long UNITS_PER_CNY = 100_000L;

    private CostUnitsConverter() {
    }

    public static BigDecimal toCny(long costUnits) {
        return BigDecimal.valueOf(costUnits)
                .divide(BigDecimal.valueOf(UNITS_PER_CNY), 2, RoundingMode.HALF_UP);
    }
}
