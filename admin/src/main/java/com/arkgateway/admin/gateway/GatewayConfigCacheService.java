package com.arkgateway.admin.gateway;

import com.arkgateway.admin.common.RedisKeyConstants;
import com.arkgateway.admin.entity.Channel;
import com.arkgateway.admin.entity.ChannelApiKey;
import com.arkgateway.admin.entity.ModelMapping;
import com.arkgateway.admin.entity.ModelPrice;
import com.arkgateway.admin.enums.ModelType;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.security.UpstreamKeyCryptoService;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.annotation.JsonNaming;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.time.LocalDateTime;
import java.util.List;

@Service
public class GatewayConfigCacheService {

    private final StringRedisTemplate stringRedisTemplate;
    private final ObjectMapper objectMapper;
    private final UpstreamKeyCryptoService upstreamKeyCryptoService;

    public GatewayConfigCacheService(
            StringRedisTemplate stringRedisTemplate,
            ObjectMapper objectMapper,
            UpstreamKeyCryptoService upstreamKeyCryptoService) {
        this.stringRedisTemplate = stringRedisTemplate;
        this.objectMapper = objectMapper;
        this.upstreamKeyCryptoService = upstreamKeyCryptoService;
    }

    public void cacheChannel(Channel channel, List<ChannelApiKey> apiKeys) {
        ChannelConfigSnapshot snapshot = new ChannelConfigSnapshot(
                channel.getId(),
                channel.getName(),
                channel.getProvider(),
                channel.getBaseUrl(),
                channel.getWeight(),
                channel.getPriority(),
                channel.getFirstChunkTimeoutMs(),
                channel.getConnectTimeoutMs(),
                channel.getReadTimeoutMs(),
                channel.getHealthCheckPath(),
                channel.getStatus(),
                apiKeys.stream().map(this::toChannelApiKeySnapshot).toList(),
                channel.getUpdatedAt()
        );
        writeJson(RedisKeyConstants.configChannel(channel.getId()), snapshot);
    }

    public void cacheModelMappings(String gatewayModelName, List<ModelMapping> mappings) {
        writeJson(
                RedisKeyConstants.configModelMappings(gatewayModelName),
                mappings.stream().map(this::toModelMappingSnapshot).toList()
        );
    }

    public void cacheModelPrice(ModelPrice modelPrice) {
        ModelPriceSnapshot snapshot = new ModelPriceSnapshot(
                modelPrice.getId(),
                modelPrice.getModelName(),
                modelPrice.getChannelId(),
                modelPrice.getPromptPricePer1m(),
                modelPrice.getPromptPriceCacheHitPer1m(),
                modelPrice.getPromptPriceCacheWritePer1m(),
                modelPrice.getCompletionPricePer1m(),
                modelPrice.getCurrency(),
                modelPrice.getStatus(),
                modelPrice.getUpdatedAt()
        );
        writeJson(RedisKeyConstants.configModelPrice(modelPrice.getModelName(), modelPrice.getChannelId()), snapshot);
    }

    public void evictModelPrice(String modelName, Long channelId) {
        if (!StringUtils.hasText(modelName) || channelId == null) {
            return;
        }
        stringRedisTemplate.delete(RedisKeyConstants.configModelPrice(modelName, channelId));
    }

    private ChannelApiKeySnapshot toChannelApiKeySnapshot(ChannelApiKey apiKey) {
        return new ChannelApiKeySnapshot(
                apiKey.getId(),
                apiKey.getName(),
                upstreamKeyCryptoService.decrypt(apiKey.getUpstreamKeyEncrypted()),
                apiKey.getKeyPrefix(),
                apiKey.getStatus(),
                apiKey.getExpiresAt()
        );
    }

    private ModelMappingSnapshot toModelMappingSnapshot(ModelMapping mapping) {
        String modelType = mapping.getModelType();
        if (modelType == null || modelType.isBlank()) {
            modelType = ModelType.NAMED.name();
        }
        return new ModelMappingSnapshot(
                mapping.getId(),
                mapping.getTenantId(),
                mapping.getGatewayModelName(),
                modelType,
                mapping.getChannelId(),
                mapping.getUpstreamModelName(),
                mapping.getWeight(),
                mapping.getCanaryPercent(),
                mapping.getStatus()
        );
    }

    private void writeJson(String redisKey, Object value) {
        try {
            stringRedisTemplate.opsForValue().set(redisKey, objectMapper.writeValueAsString(value));
        } catch (JsonProcessingException ex) {
            throw new AdminException(
                    HttpStatus.INTERNAL_SERVER_ERROR.value(),
                    "gateway_config_cache_error",
                    "Failed to serialize Gateway config snapshot"
            );
        }
    }

    @JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
    private record ChannelConfigSnapshot(
            Long id,
            String name,
            String provider,
            String baseUrl,
            Integer weight,
            Integer priority,
            Integer firstChunkTimeoutMs,
            Integer connectTimeoutMs,
            Integer readTimeoutMs,
            String healthCheckPath,
            Integer status,
            List<ChannelApiKeySnapshot> apiKeys,
            LocalDateTime updatedAt
    ) {
    }

    @JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
    private record ChannelApiKeySnapshot(
            Long id,
            String name,
            String upstreamKey,
            String keyPrefix,
            Integer status,
            LocalDateTime expiresAt
    ) {
    }

    @JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
    private record ModelMappingSnapshot(
            Long id,
            Long tenantId,
            String gatewayModelName,
            String modelType,
            Long channelId,
            String upstreamModelName,
            Integer weight,
            Integer canaryPercent,
            Integer status
    ) {
    }

    @JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
    private record ModelPriceSnapshot(
            Long id,
            String modelName,
            Long channelId,
            Long promptPricePer1m,
            Long promptPriceCacheHitPer1m,
            Long promptPriceCacheWritePer1m,
            Long completionPricePer1m,
            String currency,
            Integer status,
            LocalDateTime updatedAt
    ) {
    }
}
