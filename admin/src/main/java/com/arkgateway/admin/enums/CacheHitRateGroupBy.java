package com.arkgateway.admin.enums;

import com.arkgateway.admin.exception.AdminException;
import org.springframework.http.HttpStatus;
import org.springframework.util.StringUtils;

import java.util.Locale;

public enum CacheHitRateGroupBy {
    MODEL("model"),
    USER("user"),
    DEPARTMENT("department");

    private final String paramValue;

    CacheHitRateGroupBy(String paramValue) {
        this.paramValue = paramValue;
    }

    public String paramValue() {
        return paramValue;
    }

    public static CacheHitRateGroupBy fromParam(String raw) {
        if (!StringUtils.hasText(raw)) {
            return MODEL;
        }
        String normalized = raw.trim().toLowerCase(Locale.ROOT);
        for (CacheHitRateGroupBy value : values()) {
            if (value.paramValue.equals(normalized)) {
                return value;
            }
        }
        throw new AdminException(
                HttpStatus.BAD_REQUEST.value(),
                "invalid_group_by",
                "group_by must be one of: model, user, department"
        );
    }
}
