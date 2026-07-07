package com.arkgateway.billing.pricing;

import com.arkgateway.billing.common.RedisKeyConstants;
import com.arkgateway.billing.domain.ModelPriceSnapshot;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;

@Component
public class ModelPriceCache {

    private static final Logger log = LoggerFactory.getLogger(ModelPriceCache.class);

    private final StringRedisTemplate stringRedisTemplate;
    private final ObjectMapper objectMapper;

    public ModelPriceCache(StringRedisTemplate stringRedisTemplate, ObjectMapper objectMapper) {
        this.stringRedisTemplate = stringRedisTemplate;
        this.objectMapper = objectMapper;
    }

    public ModelPriceSnapshot get(String modelName, long channelId) {
        if (!StringUtils.hasText(modelName)) {
            return null;
        }
        String trimmed = modelName.trim();
        if (channelId > 0) {
            ModelPriceSnapshot channelPrice = load(trimmed, channelId);
            if (channelPrice != null) {
                return channelPrice;
            }
        }
        ModelPriceSnapshot modelLevelPrice = load(trimmed, null);
        if (modelLevelPrice == null) {
            log.warn("model price cache miss model={} channelId={}", trimmed, channelId);
        }
        return modelLevelPrice;
    }

    private ModelPriceSnapshot load(String modelName, Long channelId) {
        String redisKey = RedisKeyConstants.configModelPrice(modelName, channelId);
        String raw = stringRedisTemplate.opsForValue().get(redisKey);
        if (!StringUtils.hasText(raw)) {
            return null;
        }
        try {
            return objectMapper.readValue(raw, ModelPriceSnapshot.class);
        } catch (Exception ex) {
            log.error("failed to decode model price cache key={}", redisKey, ex);
            return null;
        }
    }
}
