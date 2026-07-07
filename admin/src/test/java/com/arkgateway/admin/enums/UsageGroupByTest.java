package com.arkgateway.admin.enums;

import com.arkgateway.admin.exception.AdminException;
import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

class UsageGroupByTest {

    @Test
    void parsesKnownValues() {
        assertEquals(UsageGroupBy.MODEL, UsageGroupBy.fromParam("model"));
        assertEquals(UsageGroupBy.API_KEY, UsageGroupBy.fromParam("api_key"));
        assertEquals(UsageGroupBy.DATE, UsageGroupBy.fromParam(null));
    }

    @Test
    void rejectsUnknownValue() {
        assertThrows(AdminException.class, () -> UsageGroupBy.fromParam("invalid"));
    }
}
