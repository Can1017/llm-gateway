package com.arkgateway.admin.gateway;

import com.arkgateway.admin.common.RedisKeyConstants;
import com.arkgateway.admin.entity.ConfigVersion;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.ConfigVersionMapper;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;

@Component
public class GatewayConfigNotifier {

    private final ConfigVersionMapper configVersionMapper;
    private final StringRedisTemplate stringRedisTemplate;
    private final ObjectMapper objectMapper;

    public GatewayConfigNotifier(
            ConfigVersionMapper configVersionMapper,
            StringRedisTemplate stringRedisTemplate,
            ObjectMapper objectMapper) {
        this.configVersionMapper = configVersionMapper;
        this.stringRedisTemplate = stringRedisTemplate;
        this.objectMapper = objectMapper;
    }

    public void notifyApiKeyChanged(Long apiKeyId) {
        notifyChanged("API_KEY", "APIKEY_UPDATED", apiKeyId == null ? null : String.valueOf(apiKeyId));
    }

    public void notifyChannelChanged(Long channelId) {
        notifyChanged("CHANNEL", "CHANNEL_UPDATED", String.valueOf(channelId));
    }

    public void notifyChannelApiKeyChanged(Long channelId, Long channelApiKeyId) {
        notifyChanged("CHANNEL", "CHANNEL_APIKEY_UPDATED", channelId + ":" + channelApiKeyId);
    }

    public void notifyModelMappingChanged(Long modelMappingId) {
        notifyChanged("MODEL_MAPPING", "MODEL_MAPPING_UPDATED", String.valueOf(modelMappingId));
    }

    public void notifyModelPriceChanged(String modelName, Long channelId) {
        String resourceId = channelId == null ? modelName : modelName + ":" + channelId;
        notifyChanged("MODEL_PRICE", "MODEL_PRICE_UPDATED", resourceId);
    }

    private void notifyChanged(String configType, String eventType, String resourceId) {
        ConfigVersion configVersion = configVersionMapper.selectOne(new LambdaQueryWrapper<ConfigVersion>()
                .eq(ConfigVersion::getConfigType, configType));
        if (configVersion == null) {
            configVersion = new ConfigVersion();
            configVersion.setConfigType(configType);
            configVersion.setVersion(1L);
            configVersion.setLastEvent(eventType);
            configVersionMapper.insert(configVersion);
        } else {
            configVersion.setVersion(configVersion.getVersion() + 1);
            configVersion.setLastEvent(eventType);
            configVersionMapper.updateById(configVersion);
        }

        ConfigChangeEvent event = new ConfigChangeEvent(
                eventType,
                configType,
                resourceId,
                configVersion.getVersion()
        );
        try {
            String json = objectMapper.writeValueAsString(event);
            stringRedisTemplate.opsForValue().set(RedisKeyConstants.CONFIG_VERSION, json);
            stringRedisTemplate.convertAndSend(RedisKeyConstants.GATEWAY_CONFIG_SYNC_TOPIC, json);
        } catch (JsonProcessingException ex) {
            throw new AdminException(
                    HttpStatus.INTERNAL_SERVER_ERROR.value(),
                    "config_event_serialize_failed",
                    "Failed to serialize Gateway config change event"
            );
        }
    }

    @JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
    private record ConfigChangeEvent(
            String eventType,
            String configType,
            String resourceId,
            Long version
    ) {
    }
}
