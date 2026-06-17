package com.arkgateway.admin.gateway;

import com.arkgateway.admin.common.RedisKeyConstants;
import com.arkgateway.admin.entity.ApiKey;
import com.arkgateway.admin.entity.ApiKeyRateLimit;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;

import java.util.Objects;

@Service
public class ApiKeyAuthCacheService {

    private final StringRedisTemplate stringRedisTemplate;
    private final ObjectMapper objectMapper;
    private final GatewayConfigNotifier gatewayConfigNotifier;

    public ApiKeyAuthCacheService(
            StringRedisTemplate stringRedisTemplate,
            ObjectMapper objectMapper,
            GatewayConfigNotifier gatewayConfigNotifier) {
        this.stringRedisTemplate = stringRedisTemplate;
        this.objectMapper = objectMapper;
        this.gatewayConfigNotifier = gatewayConfigNotifier;
    }

    public void cacheEnabledKey(ApiKey apiKey, ApiKeyRateLimit rateLimit) {
        if (apiKey == null || rateLimit == null) {
            return;
        }
        if (!Objects.equals(apiKey.getStatus(), EntityStatus.ENABLED.getCode())) {
            evict(apiKey.getKeyHash());
            return;
        }

        ApiKeyContext context = new ApiKeyContext(
                apiKey.getId(),
                apiKey.getTenantId(),
                apiKey.getDepartmentId(),
                apiKey.getUserId(),
                apiKey.getBillingScope(),
                apiKey.getStatus(),
                apiKey.getKeyPrefix(),
                toRateLimitPolicy(rateLimit),
                apiKey.getAllowedModels()
        );

        try {
            String json = objectMapper.writeValueAsString(context);
            stringRedisTemplate.opsForValue().set(RedisKeyConstants.authApiKey(apiKey.getKeyHash()), json);
            gatewayConfigNotifier.notifyApiKeyChanged(apiKey.getId());
        } catch (JsonProcessingException ex) {
            throw new AdminException(
                    HttpStatus.INTERNAL_SERVER_ERROR.value(),
                    "api_key_cache_error",
                    "Failed to serialize ApiKeyContext for Redis"
            );
        }
    }

    public void evict(String keyHash) {
        if (keyHash == null || keyHash.isBlank()) {
            return;
        }
        stringRedisTemplate.delete(RedisKeyConstants.authApiKey(keyHash));
    }

    private ApiKeyRateLimitPolicy toRateLimitPolicy(ApiKeyRateLimit rateLimit) {
        return new ApiKeyRateLimitPolicy(
                rateLimit.getRpmLimit(),
                rateLimit.getTpmLimit(),
                rateLimit.getDailyReqLimit(),
                rateLimit.getDailyTokenLimit(),
                rateLimit.getConcurrentLimit(),
                rateLimit.getStatus()
        );
    }
}
