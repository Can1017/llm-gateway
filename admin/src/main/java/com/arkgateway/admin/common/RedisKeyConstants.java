package com.arkgateway.admin.common;

/**
 * Centralized Redis key prefixes for the Admin control plane.
 */
public final class RedisKeyConstants {

    public static final String ADMIN_SESSION_PREFIX = "admin:session:";
    public static final String AUTH_API_KEY_PREFIX = "auth:apikey:";
    public static final String BALANCE_TENANT_PREFIX = "balance:tenant:";
    public static final String BALANCE_USER_PREFIX = "balance:user:";
    public static final String CONFIG_VERSION = "config:version";
    public static final String CONFIG_CHANNEL_PREFIX = "config:channel:";
    public static final String CONFIG_MODEL_MAPPINGS_PREFIX = "config:model:mappings:";
    public static final String CONFIG_MODEL_PRICE_PREFIX = "config:model:price:";
    public static final String GATEWAY_CONFIG_SYNC_TOPIC = "gateway-config-sync";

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

    public static String configChannel(Long channelId) {
        return CONFIG_CHANNEL_PREFIX + channelId;
    }

    public static String configModelMappings(String gatewayModelName) {
        return CONFIG_MODEL_MAPPINGS_PREFIX + gatewayModelName;
    }

    public static String configModelPrice(String modelName, Long channelId) {
        if (channelId != null && channelId > 0) {
            return CONFIG_MODEL_PRICE_PREFIX + modelName + ":" + channelId;
        }
        return CONFIG_MODEL_PRICE_PREFIX + modelName;
    }
}
