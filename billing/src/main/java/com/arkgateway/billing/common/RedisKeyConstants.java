package com.arkgateway.billing.common;

public final class RedisKeyConstants {

    public static final String BALANCE_TENANT_PREFIX = "balance:tenant:";
    public static final String BALANCE_USER_PREFIX = "balance:user:";
    public static final String BALANCE_POWER_PREFIX = "balance:power:";
    public static final String CONFIG_MODEL_PRICE_PREFIX = "config:model:price:";

    private RedisKeyConstants() {
    }

    public static String balanceTenant(long tenantId) {
        return BALANCE_TENANT_PREFIX + tenantId;
    }

    public static String balanceUser(long userId) {
        return BALANCE_USER_PREFIX + userId;
    }

    public static String balancePower(String entityType, long entityId, String idempotencyKey) {
        return BALANCE_POWER_PREFIX + entityType + ":" + entityId + ":" + idempotencyKey;
    }

    public static String configModelPrice(String modelName, Long channelId) {
        if (channelId != null && channelId > 0) {
            return CONFIG_MODEL_PRICE_PREFIX + modelName + ":" + channelId;
        }
        return CONFIG_MODEL_PRICE_PREFIX + modelName;
    }
}
