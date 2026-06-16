package com.arkgateway.admin.common;

/**
 * Centralized Redis key prefixes for the Admin control plane.
 */
public final class RedisKeyConstants {

    public static final String ADMIN_SESSION_PREFIX = "admin:session:";

    private RedisKeyConstants() {
    }

    public static String adminSession(Long adminUserId) {
        return ADMIN_SESSION_PREFIX + adminUserId;
    }
}
