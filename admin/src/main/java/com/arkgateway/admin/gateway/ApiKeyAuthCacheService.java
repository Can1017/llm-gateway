package com.arkgateway.admin.gateway;

import com.arkgateway.admin.common.RedisKeyConstants;
import com.arkgateway.admin.entity.ApiKey;
import com.arkgateway.admin.entity.ApiKeyRateLimit;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.enums.ModelAccessTier;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.ApiKeyMapper;
import com.arkgateway.admin.mapper.ApiKeyRateLimitMapper;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;

import java.util.List;
import java.util.Objects;

@Service
public class ApiKeyAuthCacheService {

    private final StringRedisTemplate stringRedisTemplate;
    private final ObjectMapper objectMapper;
    private final GatewayConfigNotifier gatewayConfigNotifier;
    private final ApiKeyPolicyResolver apiKeyPolicyResolver;
    private final ApiKeyMapper apiKeyMapper;
    private final ApiKeyRateLimitMapper apiKeyRateLimitMapper;

    public ApiKeyAuthCacheService(
            StringRedisTemplate stringRedisTemplate,
            ObjectMapper objectMapper,
            GatewayConfigNotifier gatewayConfigNotifier,
            ApiKeyPolicyResolver apiKeyPolicyResolver,
            ApiKeyMapper apiKeyMapper,
            ApiKeyRateLimitMapper apiKeyRateLimitMapper) {
        this.stringRedisTemplate = stringRedisTemplate;
        this.objectMapper = objectMapper;
        this.gatewayConfigNotifier = gatewayConfigNotifier;
        this.apiKeyPolicyResolver = apiKeyPolicyResolver;
        this.apiKeyMapper = apiKeyMapper;
        this.apiKeyRateLimitMapper = apiKeyRateLimitMapper;
    }

    public void cacheEnabledKey(ApiKey apiKey, ApiKeyRateLimit rateLimit) {
        if (apiKey == null || rateLimit == null) {
            return;
        }
        if (!Objects.equals(apiKey.getStatus(), EntityStatus.ENABLED.getCode())) {
            evict(apiKey.getKeyHash());
            return;
        }

        ApiKeyRateLimitPolicy resolvedRateLimit = apiKeyPolicyResolver.resolveRateLimit(apiKey, rateLimit);
        String resolvedAllowedModels = apiKeyPolicyResolver.resolveAllowedModels(apiKey);

        ApiKeyContext context = new ApiKeyContext(
                apiKey.getId(),
                apiKey.getTenantId(),
                apiKey.getDepartmentId(),
                apiKey.getUserId(),
                apiKey.getBillingScope(),
                apiKey.getStatus(),
                apiKey.getKeyPrefix(),
                resolvedRateLimit,
                resolvedAllowedModels,
                resolveModelAccessTier(apiKey)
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

    public void refreshByRateLimitPolicyId(Long policyId) {
        if (policyId == null) {
            return;
        }
        List<ApiKey> apiKeys = apiKeyMapper.selectList(new LambdaQueryWrapper<ApiKey>()
                .eq(ApiKey::getRateLimitPolicyId, policyId));
        for (ApiKey apiKey : apiKeys) {
            refreshApiKey(apiKey.getId());
        }
    }

    public void refreshByModelAccessPolicyId(Long policyId) {
        if (policyId == null) {
            return;
        }
        List<ApiKey> apiKeys = apiKeyMapper.selectList(new LambdaQueryWrapper<ApiKey>()
                .eq(ApiKey::getModelAccessPolicyId, policyId));
        for (ApiKey apiKey : apiKeys) {
            refreshApiKey(apiKey.getId());
        }
    }

    public void refreshApiKey(Long apiKeyId) {
        if (apiKeyId == null) {
            return;
        }
        ApiKey apiKey = apiKeyMapper.selectById(apiKeyId);
        if (apiKey == null) {
            return;
        }
        if (!Objects.equals(apiKey.getStatus(), EntityStatus.ENABLED.getCode())) {
            evict(apiKey.getKeyHash());
            gatewayConfigNotifier.notifyApiKeyChanged(apiKeyId);
            return;
        }
        ApiKeyRateLimit rateLimit = apiKeyRateLimitMapper.selectOne(new LambdaQueryWrapper<ApiKeyRateLimit>()
                .eq(ApiKeyRateLimit::getApiKeyId, apiKeyId));
        if (rateLimit == null) {
            return;
        }
        cacheEnabledKey(apiKey, rateLimit);
    }

    private String resolveModelAccessTier(ApiKey apiKey) {
        String tier = apiKey.getModelAccessTier();
        if (tier == null || tier.isBlank()) {
            return ModelAccessTier.CAPABILITY_ONLY.name();
        }
        return tier;
    }

    public void evict(String keyHash) {
        if (keyHash == null || keyHash.isBlank()) {
            return;
        }
        stringRedisTemplate.delete(RedisKeyConstants.authApiKey(keyHash));
    }
}
