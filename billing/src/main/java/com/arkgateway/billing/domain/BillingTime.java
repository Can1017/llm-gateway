package com.arkgateway.billing.domain;

import java.time.Instant;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;
import java.time.temporal.ChronoUnit;

public final class BillingTime {

    private static final DateTimeFormatter DATE_HOUR = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH");

    private BillingTime() {
    }

    public static String dateHourUtc(long epochMillis) {
        if (epochMillis <= 0) {
            epochMillis = System.currentTimeMillis();
        }
        return Instant.ofEpochMilli(epochMillis)
                .atZone(ZoneOffset.UTC)
                .truncatedTo(ChronoUnit.HOURS)
                .format(DATE_HOUR);
    }

    public static java.time.LocalDateTime localDateTimeUtc(long epochMillis) {
        if (epochMillis <= 0) {
            epochMillis = System.currentTimeMillis();
        }
        return Instant.ofEpochMilli(epochMillis).atZone(ZoneOffset.UTC).toLocalDateTime();
    }
}
