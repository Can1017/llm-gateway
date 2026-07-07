package com.arkgateway.billing.pricing;

import com.arkgateway.billing.domain.ModelPriceSnapshot;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class ModelPriceCacheTest {

    private final ObjectMapper objectMapper = new ObjectMapper();

    @Test
    void fallsBackToModelLevelPriceWhenChannelPriceMissing() throws Exception {
        StringRedisTemplate template = mock(StringRedisTemplate.class);
        @SuppressWarnings("unchecked")
        ValueOperations<String, String> ops = mock(ValueOperations.class);
        when(template.opsForValue()).thenReturn(ops);

        when(ops.get("config:model:price:text-budget:1")).thenReturn(null);
        ModelPriceSnapshot modelLevel = new ModelPriceSnapshot(
                4L, "text-budget", null, 500_000L, 0L, 500_000L, 1_000_000L, "CNY", 1
        );
        when(ops.get("config:model:price:text-budget"))
                .thenReturn(objectMapper.writeValueAsString(modelLevel));

        ModelPriceCache cache = new ModelPriceCache(template, objectMapper);
        ModelPriceSnapshot result = cache.get("text-budget", 1L);

        assertNotNull(result);
        assertEquals("text-budget", result.modelName());
        assertEquals(500_000L, result.promptPricePer1m());
    }

    @Test
    void prefersChannelPriceWhenPresent() throws Exception {
        StringRedisTemplate template = mock(StringRedisTemplate.class);
        @SuppressWarnings("unchecked")
        ValueOperations<String, String> ops = mock(ValueOperations.class);
        when(template.opsForValue()).thenReturn(ops);

        ModelPriceSnapshot channelPrice = new ModelPriceSnapshot(
                2L, "gpt-4", 2L, 3_500_000L, 1_500_000L, 4_000_000L, 10_000_000L, "CNY", 1
        );
        when(ops.get("config:model:price:gpt-4:2"))
                .thenReturn(objectMapper.writeValueAsString(channelPrice));

        ModelPriceCache cache = new ModelPriceCache(template, objectMapper);
        ModelPriceSnapshot result = cache.get("gpt-4", 2L);

        assertNotNull(result);
        assertEquals(2L, result.channelId());
        assertEquals(3_500_000L, result.promptPricePer1m());
    }
}
