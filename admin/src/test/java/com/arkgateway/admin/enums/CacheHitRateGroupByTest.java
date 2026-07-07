package com.arkgateway.admin.enums;

import com.arkgateway.admin.exception.AdminException;
import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

class CacheHitRateGroupByTest {

    @Test
    void parsesKnownValues() {
        assertEquals(CacheHitRateGroupBy.MODEL, CacheHitRateGroupBy.fromParam("model"));
        assertEquals(CacheHitRateGroupBy.USER, CacheHitRateGroupBy.fromParam("user"));
        assertEquals(CacheHitRateGroupBy.MODEL, CacheHitRateGroupBy.fromParam(null));
    }

    @Test
    void rejectsUnknownValue() {
        assertThrows(AdminException.class, () -> CacheHitRateGroupBy.fromParam("channel"));
    }
}
