package com.arkgateway.admin.gateway;

import com.arkgateway.admin.entity.ApiKey;
import com.arkgateway.admin.entity.ApiKeyRateLimit;
import com.arkgateway.admin.entity.ModelAccessPolicy;
import com.arkgateway.admin.entity.RateLimitPolicy;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.mapper.ModelAccessPolicyMapper;
import com.arkgateway.admin.mapper.RateLimitPolicyMapper;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
class ApiKeyPolicyResolverTest {

    @Mock
    private RateLimitPolicyMapper rateLimitPolicyMapper;

    @Mock
    private ModelAccessPolicyMapper modelAccessPolicyMapper;

    private ApiKeyPolicyResolver resolver;

    @BeforeEach
    void setUp() {
        resolver = new ApiKeyPolicyResolver(rateLimitPolicyMapper, modelAccessPolicyMapper, new ObjectMapper());
    }

    @Test
    void resolveRateLimitUsesInlineWhenNoPolicyLinked() {
        ApiKey apiKey = new ApiKey();
        ApiKeyRateLimit inline = new ApiKeyRateLimit();
        inline.setRpmLimit(88);
        inline.setTpmLimit(120_000);
        inline.setDailyReqLimit(-1);
        inline.setDailyTokenLimit(-1);
        inline.setConcurrentLimit(0);
        inline.setStatus(EntityStatus.ENABLED.getCode());

        ApiKeyRateLimitPolicy resolved = resolver.resolveRateLimit(apiKey, inline);

        assertEquals(88, resolved.rpmLimit());
        assertEquals(120_000, resolved.tpmLimit());
    }

    @Test
    void resolveRateLimitKeyInlineOverridesPolicyTemplate() {
        ApiKey apiKey = new ApiKey();
        apiKey.setRateLimitPolicyId(15L);

        RateLimitPolicy policy = new RateLimitPolicy();
        policy.setId(15L);
        policy.setIsEnabled(EntityStatus.ENABLED.getCode());
        policy.setRpmLimit(100);
        policy.setTpmLimit(500_000);
        policy.setDailyReqLimit(-1);
        policy.setDailyTokenLimit(10_000_000);
        policy.setConcurrentLimit(0);
        when(rateLimitPolicyMapper.selectById(15L)).thenReturn(policy);

        ApiKeyRateLimit inline = new ApiKeyRateLimit();
        inline.setRpmLimit(300);
        inline.setStatus(EntityStatus.ENABLED.getCode());

        ApiKeyRateLimitPolicy resolved = resolver.resolveRateLimit(apiKey, inline);

        assertEquals(300, resolved.rpmLimit());
        assertEquals(500_000, resolved.tpmLimit());
        assertEquals(10_000_000, resolved.dailyTokenLimit());
    }

    @Test
    void resolveAllowedModelsAppliesDenyListFromPolicy() {
        ApiKey apiKey = new ApiKey();
        apiKey.setModelAccessPolicyId(8L);

        ModelAccessPolicy policy = new ModelAccessPolicy();
        policy.setId(8L);
        policy.setIsEnabled(EntityStatus.ENABLED.getCode());
        policy.setAllowedModels("[\"qwen-max\",\"deepseek-chat\",\"gpt-4-vision-preview\"]");
        policy.setDeniedModels("[\"gpt-4-vision-preview\"]");
        when(modelAccessPolicyMapper.selectById(8L)).thenReturn(policy);

        String resolved = resolver.resolveAllowedModels(apiKey);

        assertTrue(resolved.contains("qwen-max"));
        assertTrue(resolved.contains("deepseek-chat"));
        assertTrue(!resolved.contains("gpt-4-vision-preview"));
    }

    @Test
    void resolveRateLimitFallsBackWhenPolicyDisabled() {
        ApiKey apiKey = new ApiKey();
        apiKey.setRateLimitPolicyId(15L);

        RateLimitPolicy policy = new RateLimitPolicy();
        policy.setId(15L);
        policy.setIsEnabled(EntityStatus.DISABLED.getCode());
        when(rateLimitPolicyMapper.selectById(15L)).thenReturn(policy);

        ApiKeyRateLimit inline = new ApiKeyRateLimit();
        inline.setRpmLimit(77);
        inline.setTpmLimit(100_000);
        inline.setDailyReqLimit(-1);
        inline.setDailyTokenLimit(-1);
        inline.setConcurrentLimit(0);
        inline.setStatus(EntityStatus.ENABLED.getCode());

        ApiKeyRateLimitPolicy resolved = resolver.resolveRateLimit(apiKey, inline);

        assertEquals(77, resolved.rpmLimit());
    }
}
