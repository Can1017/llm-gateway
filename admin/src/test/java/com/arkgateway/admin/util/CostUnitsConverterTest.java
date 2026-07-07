package com.arkgateway.admin.util;

import org.junit.jupiter.api.Test;

import java.math.BigDecimal;

import static org.junit.jupiter.api.Assertions.assertEquals;

class CostUnitsConverterTest {

    @Test
    void convertsMicroUnitsToCny() {
        assertEquals(new BigDecimal("89.20"), CostUnitsConverter.toCny(8_920_000L));
        assertEquals(new BigDecimal("0.01"), CostUnitsConverter.toCny(1_000L));
    }
}
