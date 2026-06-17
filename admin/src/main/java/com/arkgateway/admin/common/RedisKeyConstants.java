package com.arkgateway.admin.common;

/**
 * Centralized Redis key prefixes for the Admin control plane.
 */
public final class RedisKeyConstants {

    public static final String ADMIN_SESSION_PREFIX = "admin:session:";
    public static final String AUTH_API_KEY_PREFIX = "auth:apikey:";
    public static final String BALANCE_TENANT_PREFIX = "balance:tenant:";
    public static final String BALANCE_USER_PREFIX = "balance:user:";

    private RedisKeyConstants() {
    }

    public static String adminSession(Long adminUserId) {
        return ADMIN_SESSION_PREFIX + adminUserId;
    }

    public static String authApiKey(String keyHash) {
        return AUTH_API_KEY_PREFIX + keyHash;
    }

    public static String balanceTenant(Long tenantId) {
        return BALANCE_TENANT_PREFIX + tenantId;
    }

    public static String balanceUser(Long userId) {
        return BALANCE_USER_PREFIX + userId;
    }
}
