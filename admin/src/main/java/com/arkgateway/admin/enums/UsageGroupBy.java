package com.arkgateway.admin.enums;

import com.arkgateway.admin.exception.AdminException;
import org.springframework.http.HttpStatus;
import org.springframework.util.StringUtils;

import java.util.Locale;

public enum UsageGroupBy {
    API_KEY("api_key"),
    USER("user"),
    DEPARTMENT("department"),
    MODEL("model"),
    CHANNEL("channel"),
    DATE("date"),
    HOUR("hour");

    private final String paramValue;

    UsageGroupBy(String paramValue) {
        this.paramValue = paramValue;
    }

    public String paramValue() {
        return paramValue;
    }

    public static UsageGroupBy fromParam(String raw) {
        if (!StringUtils.hasText(raw)) {
            return DATE;
        }
        String normalized = raw.trim().toLowerCase(Locale.ROOT);
        for (UsageGroupBy value : values()) {
            if (value.paramValue.equals(normalized)) {
                return value;
            }
        }
        throw new AdminException(
                HttpStatus.BAD_REQUEST.value(),
                "invalid_group_by",
                "group_by must be one of: api_key, user, department, model, channel, date, hour"
        );
    }
}
